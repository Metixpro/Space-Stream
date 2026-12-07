package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"space-stream-bot/internal/blockstore"
	"space-stream-bot/internal/bot"
	"space-stream-bot/internal/config"
	"space-stream-bot/internal/gateway"
	"space-stream-bot/internal/store"
	"space-stream-bot/internal/tgpool"
)

func runServe(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	if err := cfg.ValidateServe(); err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return fmt.Errorf("create DATA_DIR: %w", err)
	}

	st, err := store.Open(filepath.Join(cfg.DataDir, "space-stream.db"))
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer st.Close()

	st.SetEncryptionKey(store.DeriveSecretKey(cfg.APIHash, cfg.ManagerBotToken))

	diskCacheBytes, err := st.CacheMaxBytes(ctx, cfg.CacheBytes)
	if err != nil {
		log.Warn("could not read saved disk cache setting", "err", err)
		diskCacheBytes = cfg.CacheBytes
	}
	ramCacheBytes, err := st.RAMCacheBytes(ctx, cfg.RAMCacheBytes)
	if err != nil {
		log.Warn("could not read saved RAM cache setting", "err", err)
		ramCacheBytes = cfg.RAMCacheBytes
	}
	readahead, err := st.ReadaheadBlocks(ctx, cfg.ReadaheadBlocks)
	if err != nil {
		log.Warn("could not read saved readahead setting", "err", err)
		readahead = cfg.ReadaheadBlocks
	}
	botConc, err := st.BotConcurrency(ctx, cfg.BotConcurrency)
	if err != nil {
		log.Warn("could not read saved bot concurrency setting", "err", err)
		botConc = cfg.BotConcurrency
	}
	edgeCacheSec, err := st.EdgeCacheSeconds(ctx, cfg.EdgeCacheSeconds)
	if err != nil {
		log.Warn("could not read saved edge cache setting", "err", err)
		edgeCacheSec = cfg.EdgeCacheSeconds
	}
	maxStreams, err := st.MaxActiveStreams(ctx, cfg.MaxActiveStreams)
	if err != nil {
		log.Warn("could not read saved stream limit setting", "err", err)
		maxStreams = cfg.MaxActiveStreams
	}

	var dynamicTokens []string
	savedBots, err := st.ListStreamBots(ctx)
	if err != nil {
		log.Warn("could not load saved dynamic stream bots", "err", err)
	} else {
		for _, sb := range savedBots {
			dynamicTokens = append(dynamicTokens, sb.Token)
		}
	}

	cache, err := blockstore.OpenWithRAM(filepath.Join(cfg.DataDir, "cache"), diskCacheBytes, ramCacheBytes)
	if err != nil {
		return fmt.Errorf("open block cache: %w", err)
	}

	pool, err := tgpool.New(tgpool.Options{
		APIID:         cfg.APIID,
		APIHash:       cfg.APIHash,
		Tokens:        cfg.StreamBotTokens,
		DynamicTokens: dynamicTokens,
		Concurrency:   botConc,
		SessionDir:    filepath.Join(cfg.DataDir, "sessions"),
		Log:           log,
	})
	if err != nil {
		return fmt.Errorf("initialize stream pool: %w", err)
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	pool.Start(runCtx)
	settleCtx, cancelSettle := context.WithTimeout(runCtx, 25*time.Second)
	pool.WaitSettled(settleCtx)
	cancelSettle()
	log.Info("stream bot pool settled", "ready", pool.ReadyCount(), "total", len(pool.Statuses()))

	controls := gateway.NewRuntimeControls(readahead, edgeCacheSec, maxStreams)
	engine := gateway.NewEngine(cache, pool, log)
	handler := gateway.Handler(engine, st, gateway.Options{
		BasePath:           cfg.BasePath(),
		Controls:           controls,
		RelaySharedSecret:  cfg.RelaySharedSecret,
		RelayRequireSecret: cfg.RelayRequireSecret,
		Store:              st,
		Uploader:           pool,
		DefaultChannelID:   cfg.InitialChannelID,
		PublicBaseURL:      cfg.PublicBaseURL,
	}, log)

	// No WriteTimeout: video streaming responses remain open for the duration of playback.
	httpSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	apiClient := bot.NewClient(cfg.BotAPIBaseURL, cfg.ManagerBotToken, nil)
	mgr := bot.NewManager(apiClient, st, pool, bot.Options{
		AllowedUserIDs:   cfg.AllowedUserIDs,
		PublicBaseURL:    cfg.PublicBaseURL,
		DefaultLanguage:  cfg.DefaultLanguage,
		InitialChannelID: cfg.InitialChannelID,
		Cache:            cache,
		Gateway:          controls,
		Log:              log,
	})

	errCh := make(chan error, 2)
	go func() {
		log.Info("HTTP streaming gateway listening", "addr", cfg.ListenAddr, "base_path", cfg.BasePath())
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("http server: %w", err)
		}
	}()

	go func() {
		if err := mgr.Run(runCtx); err != nil && runCtx.Err() == nil {
			errCh <- fmt.Errorf("management bot: %w", err)
		}
	}()

	var runErr error
	select {
	case <-ctx.Done():
		log.Info("shutdown signal received")
	case err := <-errCh:
		runErr = err
		cancel()
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Warn("http server shutdown error", "err", err)
	}
	cancel()
	return runErr
}
