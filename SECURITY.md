# Security Policy — Space Stream Bot

## Security model

- **Secrets stay off chat and out of Git:** `TELEGRAM_API_ID`, `TELEGRAM_API_HASH`,
  `MANAGER_BOT_TOKEN`, and `STREAM_BOT_TOKENS` are configured once locally on the server
  (`space-stream-bot init`, environment variables, or a `0600` config file). They are never
  requested in Telegram chat, never logged, and never placed in stream URLs.
- **Bot access control:** Management bot commands and inline buttons work exclusively in
  private chats and only for numeric Telegram user IDs listed in `ALLOWED_USER_IDS`.
- **Capability stream links:** Every issued stream URL uses an independent 192-bit random
  token mapped server-side to one exact `(channel_id, message_id)` pair. Anyone who possesses
  that link can stream that specific video until it expires or is revoked.
- **Transport security:** Bind `LISTEN_ADDR` to loopback (`127.0.0.1:8098`) and expose
  streams only over HTTPS behind Caddy or another TLS-terminating reverse proxy.
- **File permissions:** Keep `config.env`, `DATA_DIR/space-stream.db`, and `DATA_DIR/sessions/*.json`
  readable only by the dedicated service user (`0600` / `0700`).
