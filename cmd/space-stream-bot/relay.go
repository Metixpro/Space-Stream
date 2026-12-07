package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"space-stream-bot/internal/blockstore"
	"space-stream-bot/internal/config"
	"space-stream-bot/internal/gateway"
	"space-stream-bot/internal/relay"
)

func runRelay(ctx context.Context, envPath string, args []string, log *slog.Logger) error {
	fs := flag.NewFlagSet("relay", flag.ContinueOnError)
	checkOnly := fs.Bool("check", false, "verify Origin connectivity and exit")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if envPath != "" {
		if insecure, mode, err := config.CheckEnvFilePermissions(envPath); err == nil && insecure {
			log.Warn("relay config file is readable by group or others; restrict it with chmod 600", "path", envPath, "mode", fmt.Sprintf("%04o", mode))
		}
	}

	cfg, err := relay.LoadConfig(envPath)
	if err != nil {
		return fmt.Errorf("relay configuration errors:\n%w", err)
	}

	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return fmt.Errorf("create RELAY_DATA_DIR: %w", err)
	}
	cache, err := blockstore.OpenWithRAM(filepath.Join(cfg.DataDir, "cache"), cfg.CacheBytes, cfg.RAMCacheBytes)
	if err != nil {
		return fmt.Errorf("open relay block cache: %w", err)
	}

	controls := gateway.NewRuntimeControls(cfg.ReadaheadBlocks, 0, cfg.MaxActiveStreams)
	srv, err := relay.New(relay.Options{
		Config:   cfg,
		Cache:    cache,
		Controls: controls,
		Log:      log,
	})
	if err != nil {
		return err
	}

	if *checkOnly {
		checkCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		if err := srv.CheckOrigin(checkCtx); err != nil {
			return fmt.Errorf("relay origin check failed: %w", err)
		}
		fmt.Printf("Relay origin check: OK (%s)\n", cfg.OriginURL)
		return nil
	}

	httpSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("edge relay gateway listening",
			"addr", cfg.ListenAddr,
			"base_path", cfg.BasePath,
			"origin", cfg.OriginURL,
			"disk_cache_mb", cfg.CacheBytes>>20,
			"ram_cache_mb", cfg.RAMCacheBytes>>20,
		)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("relay http server: %w", err)
		}
	}()

	var runErr error
	select {
	case <-ctx.Done():
		log.Info("relay shutdown signal received")
	case err := <-errCh:
		runErr = err
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Warn("relay http server shutdown error", "err", err)
	}
	return runErr
}
