package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"

	"golang.org/x/term"

	"space-stream-bot/internal/config"
)

func runInit(defaultEnvPath string, args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	targetPath := fs.String("env", defaultEnvPath, "path to write the restricted (0600) config file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return runInitInteractive(*targetPath, os.Stdin, os.Stdout)
}

func runInitInteractive(envPath string, in io.Reader, out io.Writer) error {
	fmt.Fprintf(out, "Space Stream Bot — One-Time Local Configuration\n")
	fmt.Fprintf(out, "Config file: %s (permissions will be set to 0600)\n", envPath)
	fmt.Fprintf(out, "Secrets are never printed back and must never be entered in Telegram chat or Git.\n\n")

	br := bufio.NewReader(in)
	ttyFD := -1
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		ttyFD = int(f.Fd())
	}

	readLine := func(prompt, def string, secret bool) (string, error) {
		if def != "" && !secret {
			fmt.Fprintf(out, "%s [%s]: ", prompt, def)
		} else {
			fmt.Fprintf(out, "%s: ", prompt)
		}
		var line string
		var err error
		if secret && ttyFD >= 0 {
			raw, readErr := term.ReadPassword(ttyFD)
			fmt.Fprintln(out)
			if readErr != nil {
				return "", readErr
			}
			line = string(raw)
		} else {
			line, err = br.ReadString('\n')
			if err != nil && !errors.Is(err, io.EOF) {
				return "", err
			}
		}
		line = strings.TrimSpace(line)
		if line == "" {
			line = def
		}
		return line, nil
	}

	apiIDStr, err := readLine("TELEGRAM_API_ID (from my.telegram.org)", "", false)
	if err != nil {
		return err
	}
	apiID, err := strconv.Atoi(config.NormalizeDigits(apiIDStr))
	if err != nil || apiID <= 0 {
		return errors.New("TELEGRAM_API_ID must be a positive integer")
	}

	apiHash, err := readLine("TELEGRAM_API_HASH (hidden input on TTY)", "", true)
	if err != nil {
		return err
	}
	if apiHash == "" {
		return errors.New("TELEGRAM_API_HASH is required")
	}

	managerToken, err := readLine("MANAGER_BOT_TOKEN (hidden input on TTY)", "", true)
	if err != nil {
		return err
	}
	mgrBotID, err := config.BotID(managerToken)
	if err != nil {
		return fmt.Errorf("MANAGER_BOT_TOKEN invalid: %w", err)
	}

	streamTokensRaw, err := readLine("STREAM_BOT_TOKENS (comma-separated, hidden input on TTY)", "", true)
	if err != nil {
		return err
	}
	streamTokens, err := config.ParseTokens(streamTokensRaw)
	if err != nil {
		return fmt.Errorf("STREAM_BOT_TOKENS invalid: %w", err)
	}

	allowedRaw, err := readLine("ALLOWED_USER_IDS (comma-separated numeric Telegram user IDs)", "", false)
	if err != nil {
		return err
	}
	allowedIDs, err := config.ParseAllowedUserIDs(allowedRaw)
	if err != nil {
		return fmt.Errorf("ALLOWED_USER_IDS invalid: %w", err)
	}

	publicURL, err := readLine("PUBLIC_BASE_URL (e.g. https://stream.example.com)", "", false)
	if err != nil {
		return err
	}
	u, err := url.Parse(publicURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("PUBLIC_BASE_URL must be a valid http or https URL")
	}
	publicURL = strings.TrimRight(publicURL, "/")

	listenAddr, err := readLine("LISTEN_ADDR", "127.0.0.1:8098", false)
	if err != nil {
		return err
	}
	dataDir, err := readLine("DATA_DIR", "/var/lib/space-stream-bot", false)
	if err != nil {
		return err
	}
	cacheMBStr, err := readLine("CACHE_MAX_MB", "2048", false)
	if err != nil {
		return err
	}
	cacheMB, err := strconv.Atoi(config.NormalizeDigits(cacheMBStr))
	if err != nil || cacheMB < 0 {
		return errors.New("CACHE_MAX_MB must be a non-negative integer")
	}
	defLang, err := readLine("DEFAULT_LANGUAGE (fa or en)", "fa", false)
	if err != nil {
		return err
	}
	defLang = strings.ToLower(strings.TrimSpace(defLang))
	if defLang != "fa" && defLang != "en" {
		return errors.New("DEFAULT_LANGUAGE must be 'fa' or 'en'")
	}

	allowedStrs := make([]string, len(allowedIDs))
	for i, id := range allowedIDs {
		allowedStrs[i] = strconv.FormatInt(id, 10)
	}

	orderedKeys := []string{
		"TELEGRAM_API_ID",
		"TELEGRAM_API_HASH",
		"MANAGER_BOT_TOKEN",
		"STREAM_BOT_TOKENS",
		"ALLOWED_USER_IDS",
		"PUBLIC_BASE_URL",
		"LISTEN_ADDR",
		"DATA_DIR",
		"CACHE_MAX_MB",
		"STREAM_BOT_CONCURRENCY",
		"READAHEAD_BLOCKS",
		"DEFAULT_LANGUAGE",
	}
	values := map[string]string{
		"TELEGRAM_API_ID":        strconv.Itoa(apiID),
		"TELEGRAM_API_HASH":      apiHash,
		"MANAGER_BOT_TOKEN":      managerToken,
		"STREAM_BOT_TOKENS":      strings.Join(streamTokens, ","),
		"ALLOWED_USER_IDS":       strings.Join(allowedStrs, ","),
		"PUBLIC_BASE_URL":        publicURL,
		"LISTEN_ADDR":            listenAddr,
		"DATA_DIR":               dataDir,
		"CACHE_MAX_MB":           strconv.Itoa(cacheMB),
		"STREAM_BOT_CONCURRENCY": "2",
		"READAHEAD_BLOCKS":       "4",
		"DEFAULT_LANGUAGE":       defLang,
	}

	if err := config.WriteEnvFile(envPath, orderedKeys, values); err != nil {
		return err
	}

	streamIDs := make([]string, len(streamTokens))
	for i, tok := range streamTokens {
		id, _ := config.BotID(tok)
		streamIDs[i] = strconv.FormatInt(id, 10)
	}
	fmt.Fprintf(out, "\nSaved restricted configuration to %s (mode 0600).\n", envPath)
	fmt.Fprintf(out, "  Manager bot ID : %d\n", mgrBotID)
	fmt.Fprintf(out, "  Stream bot IDs : %s\n", strings.Join(streamIDs, ", "))
	fmt.Fprintf(out, "  Allowed users  : %s\n", strings.Join(allowedStrs, ", "))
	fmt.Fprintf(out, "  Public URL     : %s\n", publicURL)
	fmt.Fprintf(out, "  Listen address : %s\n", listenAddr)
	fmt.Fprintf(out, "  Data directory : %s\n", dataDir)
	return nil
}
