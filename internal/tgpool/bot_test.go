package tgpool

import (
	"context"
	"testing"
	"time"

	"github.com/gotd/td/tg"
)

func docMessage(id int, date int, doc *tg.Document, caption string, fromBotID int64) *tg.Message {
	m := &tg.Message{
		ID:      id,
		Date:    date,
		Message: caption,
		Media:   &tg.MessageMediaDocument{Document: doc},
	}
	if fromBotID > 0 {
		m.FromID = &tg.PeerUser{UserID: fromBotID}
	}
	return m
}

func TestPaceLookupSpacesAndCancels(t *testing.T) {
	b := &bot{}
	gap := 40 * time.Millisecond
	start := time.Now()
	if err := b.waitLookup(context.Background(), gap); err != nil {
		t.Fatal(err)
	}
	if err := b.waitLookup(context.Background(), gap); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) < gap-10*time.Millisecond {
		t.Fatalf("second lookup elapsed %s, want at least %s", time.Since(start), gap)
	}

	b2 := &bot{}
	if err := b2.waitLookup(context.Background(), time.Hour); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := b2.waitLookup(ctx, time.Hour); err == nil {
		t.Fatal("expected context deadline error")
	}
}

func TestVideoFileFromMessageHandlesVideoDocumentsOldAndBotUploads(t *testing.T) {
	name := func(n string) tg.DocumentAttributeClass { return &tg.DocumentAttributeFilename{FileName: n} }
	tests := []struct {
		label    string
		msg      *tg.Message
		wantOK   bool
		wantMIME string
		wantExt  string
	}{
		{
			label: "standard mp4 video",
			msg: docMessage(7, 1600000000, &tg.Document{
				ID: 101, Size: 5000, MimeType: "video/mp4",
				Attributes: []tg.DocumentAttributeClass{
					&tg.DocumentAttributeVideo{W: 1920, H: 1080},
					name("Sample.mp4"),
				},
			}, "old post", 0),
			wantOK: true, wantMIME: "video/mp4", wantExt: ".mp4",
		},
		{
			label: "mkv uploaded as generic document by bot",
			msg: docMessage(8, 1700000000, &tg.Document{
				ID: 102, Size: 9000, MimeType: "application/octet-stream",
				Attributes: []tg.DocumentAttributeClass{name("Film.1080p.MKV")},
			}, "bot upload", 999888),
			wantOK: true, wantMIME: "video/x-matroska", wantExt: ".mkv",
		},
		{
			label: "mp4 uploaded as generic document",
			msg: docMessage(9, 1700000000, &tg.Document{
				ID: 103, Size: 8000, MimeType: "application/octet-stream",
				Attributes: []tg.DocumentAttributeClass{name("Episode01.mp4")},
			}, "", 0),
			wantOK: true, wantMIME: "video/mp4", wantExt: ".mp4",
		},
		{
			label: "zero-byte document rejected",
			msg: docMessage(10, 1700000000, &tg.Document{
				ID: 104, Size: 0, MimeType: "video/mp4",
				Attributes: []tg.DocumentAttributeClass{name("empty.mp4")},
			}, "", 0),
			wantOK: false,
		},
		{
			label: "round video note rejected",
			msg: docMessage(11, 1700000000, &tg.Document{
				ID: 105, Size: 2000, MimeType: "video/mp4",
				Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeVideo{RoundMessage: true}},
			}, "", 0),
			wantOK: false,
		},
		{
			label: "audio mp3 rejected",
			msg: docMessage(12, 1700000000, &tg.Document{
				ID: 106, Size: 2000, MimeType: "audio/mpeg",
				Attributes: []tg.DocumentAttributeClass{name("track.mp3")},
			}, "", 0),
			wantOK: false,
		},
		{
			label: "subtitle srt rejected",
			msg: docMessage(13, 1700000000, &tg.Document{
				ID: 107, Size: 500, MimeType: "text/plain",
				Attributes: []tg.DocumentAttributeClass{name("movie.srt")},
			}, "", 0),
			wantOK: false,
		},
		{
			label: "zip archive rejected",
			msg: docMessage(14, 1700000000, &tg.Document{
				ID: 108, Size: 500, MimeType: "application/zip",
				Attributes: []tg.DocumentAttributeClass{name("movie.zip")},
			}, "", 0),
			wantOK: false,
		},
		{
			label: "video sticker rejected",
			msg: docMessage(15, 1700000000, &tg.Document{
				ID: 109, Size: 500, MimeType: "video/webm",
				Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeSticker{}},
			}, "", 0),
			wantOK: false,
		},
		{
			label:  "text message rejected",
			msg:    &tg.Message{ID: 16, Message: "plain text"},
			wantOK: false,
		},
		{
			label:  "photo message rejected",
			msg:    &tg.Message{ID: 17, Media: &tg.MessageMediaPhoto{}},
			wantOK: false,
		},
		{
			label:  "empty document rejected",
			msg:    &tg.Message{ID: 18, Media: &tg.MessageMediaDocument{Document: &tg.DocumentEmpty{}}},
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.label, func(t *testing.T) {
			got := messageFromTG(tc.msg, 555)
			if !got.Exists {
				t.Fatal("Exists should be true for *tg.Message")
			}
			if got.IsVideo != tc.wantOK {
				t.Fatalf("IsVideo = %v, want %v (file=%+v)", got.IsVideo, tc.wantOK, got.File)
			}
			if tc.wantOK {
				if got.File == nil {
					t.Fatal("File is nil")
				}
				if got.File.MIME != tc.wantMIME || got.File.Ext != tc.wantExt {
					t.Errorf("MIME=%q Ext=%q, want %q %q", got.File.MIME, got.File.Ext, tc.wantMIME, tc.wantExt)
				}
			}
		})
	}
}
