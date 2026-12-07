// Package media holds the core video file and Telegram message types for Space Stream Bot.
//
// Derived from github.com/Aryan-mor/jellyfin-telegram (GPL-3.0) and modified for
// Space Stream Bot (2026-12-06).
package media

import (
	"fmt"
	"path"
	"strings"
	"time"
)

// BlockSize is the 1 MiB unit of every MTProto file read and of the LRU disk cache.
const BlockSize int64 = 1 << 20

var videoExtensions = map[string]string{
	".mkv":  "video/x-matroska",
	".mp4":  "video/mp4",
	".m4v":  "video/x-m4v",
	".mov":  "video/quicktime",
	".avi":  "video/x-msvideo",
	".webm": "video/webm",
	".ts":   "video/mp2t",
	".m2ts": "video/mp2t",
	".wmv":  "video/x-ms-wmv",
	".flv":  "video/x-flv",
	".mpg":  "video/mpeg",
	".mpeg": "video/mpeg",
	".3gp":  "video/3gpp",
	".ogv":  "video/ogg",
}

var mimeToExt = map[string]string{
	"video/x-matroska": ".mkv",
	"video/matroska":   ".mkv",
	"video/mp4":        ".mp4",
	"video/x-m4v":      ".m4v",
	"video/quicktime":  ".mov",
	"video/x-msvideo":  ".avi",
	"video/webm":       ".webm",
	"video/mp2t":       ".ts",
	"video/x-ms-wmv":   ".wmv",
	"video/x-flv":      ".flv",
	"video/mpeg":       ".mpeg",
	"video/3gpp":       ".3gp",
	"video/ogg":        ".ogv",
}

// File describes a verified video document stored in a private Telegram channel.
type File struct {
	ChannelID int64
	MessageID int
	DocID     int64
	Size      int64
	Width     int
	Height    int
	MIME      string
	FileName  string
	Ext       string
	Caption   string
	Date      time.Time
}

// Message is the result of inspecting a single message in a Telegram channel.
type Message struct {
	ID        int
	ChannelID int64
	// Exists is false when the message ID was never used or has been deleted.
	Exists bool
	// HasMedia is true when the message holds any Telegram media attachment.
	HasMedia bool
	// IsVideo is true only when the message holds a streamable video document
	// (including MKV/MP4 uploaded as a Telegram Document).
	IsVideo bool
	Text    string
	Date    time.Time
	File    *File
}

// IsVideoExtension reports whether ext (with leading dot, case-insensitive) is a supported video extension.
func IsVideoExtension(ext string) bool {
	_, ok := videoExtensions[strings.ToLower(strings.TrimSpace(ext))]
	return ok
}

// IsVideoDocument decides whether a Telegram document represents a streamable video.
// Round video notes, voice messages, and stickers are rejected. MKV/MP4 uploaded as
// generic Document files (often with application/octet-stream MIME) are accepted.
func IsVideoDocument(rawMIME, fileName string, hasVideoAttr, isRound, isVoice, isSticker bool) bool {
	if isRound || isVoice || isSticker {
		return false
	}
	mime := strings.ToLower(strings.TrimSpace(rawMIME))
	if idx := strings.IndexByte(mime, ';'); idx >= 0 {
		mime = strings.TrimSpace(mime[:idx])
	}
	ext := strings.ToLower(path.Ext(strings.TrimSpace(fileName)))
	if IsVideoExtension(ext) {
		return true
	}
	if strings.HasPrefix(mime, "video/") {
		return true
	}
	if hasVideoAttr {
		return true
	}
	return false
}

// NormalizeVideoMIME returns an accurate video Content-Type for players such as VLC and MX Player.
// When Telegram labels a Document upload as application/octet-stream, the MIME is inferred from
// the file extension (e.g. .mkv -> video/x-matroska, .mp4 -> video/mp4).
func NormalizeVideoMIME(rawMIME, fileName string) string {
	mime := strings.ToLower(strings.TrimSpace(rawMIME))
	if idx := strings.IndexByte(mime, ';'); idx >= 0 {
		mime = strings.TrimSpace(mime[:idx])
	}
	ext := strings.ToLower(path.Ext(strings.TrimSpace(fileName)))
	if ext != "" {
		if inferred, ok := videoExtensions[ext]; ok {
			if mime == "" || mime == "application/octet-stream" || !strings.HasPrefix(mime, "video/") {
				return inferred
			}
		}
	}
	if strings.HasPrefix(mime, "video/") {
		if mime == "video/matroska" {
			return "video/x-matroska"
		}
		return mime
	}
	return "video/mp4"
}

// VideoExtension returns a clean lowercase video extension (with leading dot, e.g. ".mkv" or ".mp4").
func VideoExtension(fileName, mime string) string {
	ext := strings.ToLower(path.Ext(strings.TrimSpace(fileName)))
	if IsVideoExtension(ext) {
		return ext
	}
	m := strings.ToLower(strings.TrimSpace(mime))
	if idx := strings.IndexByte(m, ';'); idx >= 0 {
		m = strings.TrimSpace(m[:idx])
	}
	if inferred, ok := mimeToExt[m]; ok {
		return inferred
	}
	return ".mp4"
}

// SafeFileName returns a non-empty, single-path-segment filename for display and HTTP headers.
func SafeFileName(fileName string, messageID int, mime string) string {
	clean := strings.TrimSpace(fileName)
	clean = strings.ReplaceAll(clean, "\r", "")
	clean = strings.ReplaceAll(clean, "\n", "")
	clean = strings.ReplaceAll(clean, "\\", "/")
	clean = path.Base(clean)
	if clean == "" || clean == "." || clean == "/" {
		return fmt.Sprintf("video_%d%s", messageID, VideoExtension("", mime))
	}
	return clean
}
