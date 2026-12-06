package media

import "testing"

func TestIsVideoDocument(t *testing.T) {
	tests := []struct {
		name      string
		mime      string
		fileName  string
		videoAttr bool
		round     bool
		voice     bool
		sticker   bool
		want      bool
	}{
		{"normal mp4 video", "video/mp4", "clip.mp4", true, false, false, false, true},
		{"mkv uploaded as octet-stream document", "application/octet-stream", "Movie.2026.1080p.MKV", false, false, false, false, true},
		{"mp4 uploaded as octet-stream document", "application/octet-stream", "sample.mp4", false, false, false, false, true},
		{"mkv with video/x-matroska mime", "video/x-matroska", "film.mkv", false, false, false, false, true},
		{"video mime without filename", "video/webm", "", false, false, false, false, true},
		{"video attr without extension", "application/octet-stream", "blob", true, false, false, false, true},
		{"round video note rejected", "video/mp4", "circle.mp4", false, true, false, false, false},
		{"voice message rejected", "audio/ogg", "voice.ogg", false, false, true, false, false},
		{"sticker rejected", "video/webm", "sticker.webm", false, false, false, true, false},
		{"audio mp3 rejected", "audio/mpeg", "song.mp3", false, false, false, false, false},
		{"photo png rejected", "image/png", "poster.png", false, false, false, false, false},
		{"zip archive rejected", "application/zip", "movie.zip", false, false, false, false, false},
		{"subtitle srt rejected", "text/plain", "movie.srt", false, false, false, false, false},
		{"pdf rejected", "application/pdf", "manual.pdf", false, false, false, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := IsVideoDocument(tc.mime, tc.fileName, tc.videoAttr, tc.round, tc.voice, tc.sticker)
			if got != tc.want {
				t.Fatalf("IsVideoDocument(%q, %q) = %v, want %v", tc.mime, tc.fileName, got, tc.want)
			}
		})
	}
}

func TestNormalizeVideoMIMEAndExtension(t *testing.T) {
	if got := NormalizeVideoMIME("application/octet-stream", "movie.MKV"); got != "video/x-matroska" {
		t.Errorf("mkv document mime = %q, want video/x-matroska", got)
	}
	if got := NormalizeVideoMIME("application/octet-stream", "movie.mp4"); got != "video/mp4" {
		t.Errorf("mp4 document mime = %q, want video/mp4", got)
	}
	if got := NormalizeVideoMIME("video/matroska", "movie.mkv"); got != "video/x-matroska" {
		t.Errorf("matroska alias mime = %q, want video/x-matroska", got)
	}
	if got := VideoExtension("film.MKV", "application/octet-stream"); got != ".mkv" {
		t.Errorf("ext = %q, want .mkv", got)
	}
	if got := VideoExtension("", "video/x-matroska"); got != ".mkv" {
		t.Errorf("ext from mime = %q, want .mkv", got)
	}
}

func TestSafeFileName(t *testing.T) {
	if got := SafeFileName("../../evil/movie.mkv\r\n", 12, "video/x-matroska"); got != "movie.mkv" {
		t.Errorf("SafeFileName = %q", got)
	}
	if got := SafeFileName("", 42, "video/x-matroska"); got != "video_42.mkv" {
		t.Errorf("fallback SafeFileName = %q", got)
	}
}
