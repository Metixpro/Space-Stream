package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"space-stream-bot/internal/bot"
	"space-stream-bot/internal/config"
	"space-stream-bot/internal/store"
	"space-stream-bot/internal/tgpool"
)

func runCheck(ctx context.Context, cfg config.Config, args []string, log *slog.Logger) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	sampleMsg := fs.Int("sample-msg", 0, "optional sample message ID in the configured channel to verify reading")
	if err := fs.Parse(args); err != nil {
		return err
	}

	checkCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	// 1. Verify management bot token via Bot API getMe.
	apiClient := bot.NewClient(cfg.BotAPIBaseURL, cfg.ManagerBotToken, nil)
	me, err := apiClient.GetMe(checkCtx)
	if err != nil {
		return fmt.Errorf("management bot check failed: %w", err)
	}
	fmt.Printf("Management bot: OK (id=%d username=@%s)\n", me.ID, me.Username)

	// 2. Connect stream bot pool via MTProto.
	pool, err := tgpool.New(tgpool.Options{
		APIID:       cfg.APIID,
		APIHash:     cfg.APIHash,
		Tokens:      cfg.StreamBotTokens,
		Concurrency: cfg.BotConcurrency,
		SessionDir:  filepath.Join(cfg.DataDir, "sessions"),
		Log:         log,
	})
	if err != nil {
		return fmt.Errorf("create stream pool: %w", err)
	}
	poolCtx, stopPool := context.WithCancel(checkCtx)
	defer stopPool()
	pool.Start(poolCtx)
	pool.WaitSettled(checkCtx)

	ready := 0
	for _, st := range pool.Statuses() {
		if st.Ready {
			ready++
			fmt.Printf("Stream bot %d (@%s): READY\n", st.ID, st.Username)
		} else {
			fmt.Printf("Stream bot %d: FAILED (%v)\n", st.ID, st.Err)
		}
	}
	if ready == 0 {
		return errors.New("no stream bots connected")
	}

	// 3. Optionally verify channel + sample message if configured and requested.
	channelID := cfg.InitialChannelID
	if st, openErr := store.Open(filepath.Join(cfg.DataDir, "space-stream.db")); openErr == nil {
		defer st.Close()
		if ch, ok, _ := st.Channel(checkCtx); ok {
			channelID = ch.ID
		}
	}
	if channelID > 0 && *sampleMsg > 0 {
		res, err := pool.VerifyChannelAndMessage(checkCtx, channelID, *sampleMsg)
		if err != nil {
			return fmt.Errorf("channel verification failed: %w", err)
		}
		fmt.Printf("Private channel: OK (id=%s title=%q sample_msg=%d accessible_bots=%d/%d video=%v)\n",
			config.FormatChannelID(channelID), res.ChannelTitle, *sampleMsg, res.AccessibleBots, res.ReadyBots, res.Message.IsVideo)
		if res.Message.File != nil {
			f := res.Message.File
			fmt.Printf("Sample file: doc_id=%d size=%d mime=%q file=%q\n", f.DocID, f.Size, f.MIME, f.FileName)
		}
	} else if channelID > 0 {
		fmt.Printf("Private channel configured: %s (pass -sample-msg <id> or use /channel in bot to verify reading)\n", config.FormatChannelID(channelID))
	} else {
		fmt.Println("Private channel: not configured yet (set it inside the bot with /channel)")
	}
	return nil
}
