// Command space-stream-bot serves direct HTTPS video streams from a private Telegram channel,
// managed exclusively through a private Telegram bot.
//
// Derived from github.com/Aryan-mor/jellyfin-telegram (GPL-3.0) and modified for
// Space Stream Bot (2026-12-06).
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"space-stream-bot/internal/config"
)

var (
	buildVersion = "2.1.1"
	buildCommit  = "dev"
	buildDate    = "unknown"
)

const usage = `Usage: space-stream-bot [-env FILE] [-v] [-version] <command> [options]

Commands:
  serve    Run the Origin HTTP streaming gateway and Telegram management bot (default)
  relay    Run a high-concurrency Iran Edge Caching Relay server (no Telegram creds needed)
  init     One-time local CLI setup to write a restricted (0600) config file
  check    Verify config, management bot, and MTProto stream bots, then exit
  version  Print build version, commit, date, and Go runtime details

Examples:
  space-stream-bot init -env /etc/space-stream-bot/config.env
  space-stream-bot -env /etc/space-stream-bot/config.env check
  space-stream-bot -env /etc/space-stream-bot/config.env serve
  space-stream-bot -env /etc/space-stream-relay/relay.env relay -check
  space-stream-bot -env /etc/space-stream-relay/relay.env relay
  space-stream-bot version
`

func main() {
	envPath := flag.String("env", ".env", "path to the restricted config env file")
	verbose := flag.Bool("v", false, "enable debug logging")
	showVersion := flag.Bool("version", false, "print build version and exit")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Parse()

	if *showVersion {
		printVersion()
		return
	}

	level := slog.LevelInfo
	if *verbose {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cmd := "serve"
	var args []string
	if flag.NArg() > 0 {
		cmd = flag.Arg(0)
		args = flag.Args()[1:]
	}

	var err error
	switch cmd {
	case "version":
		printVersion()
		return
	case "relay":
		err = runRelay(ctx, *envPath, args, log)
	case "init":
		err = runInit(*envPath, args)
	case "check":
		cfg, loadErr := loadConfigOrExit(*envPath, log)
		if loadErr != nil {
			os.Exit(2)
		}
		err = runCheck(ctx, cfg, args, log)
	case "serve":
		cfg, loadErr := loadConfigOrExit(*envPath, log)
		if loadErr != nil {
			os.Exit(2)
		}
		err = runServe(ctx, cfg, log)
	default:
		flag.Usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func printVersion() {
	fmt.Printf("space-stream-bot %s (commit=%s built=%s go=%s %s/%s)\n",
		buildVersion, buildCommit, buildDate, runtime.Version(), runtime.GOOS, runtime.GOARCH)
}

func loadConfigOrExit(envPath string, log *slog.Logger) (config.Config, error) {
	if envPath != "" {
		if insecure, mode, err := config.CheckEnvFilePermissions(envPath); err == nil && insecure {
			log.Warn("config file is readable by group or others; restrict it with chmod 600", "path", envPath, "mode", fmt.Sprintf("%04o", mode))
		}
	}
	cfg, err := config.Load(envPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Configuration errors:\n%v\n", err)
		return config.Config{}, err
	}
	return cfg, nil
}
