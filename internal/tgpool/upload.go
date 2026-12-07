package tgpool

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"

	"github.com/gotd/td/telegram/uploader"
	"github.com/gotd/td/tg"

	"space-stream-bot/internal/media"
)

// UploadVideo uploads a local video file directly into channelID via an active MTProto stream bot
// and returns the verified media.File metadata (with cached document location for instant streaming).
func (p *Pool) UploadVideo(ctx context.Context, channelID int64, filePath, fileName, mime, caption string) (media.File, error) {
	var out media.File
	err := p.call(ctx, channelID, 0, false, func(w worker) error {
		var err error
		out, err = w.uploadVideo(ctx, channelID, filePath, fileName, mime, caption)
		return err
	})
	return out, err
}

func (b *bot) uploadVideo(ctx context.Context, channelID int64, filePath, fileName, mime, caption string) (media.File, error) {
	api, err := b.conn()
	if err != nil {
		return media.File{}, err
	}
	in, err := b.inputFor(ctx, api, channelID)
	if err != nil {
		return media.File{}, err
	}

	normMIME := media.NormalizeVideoMIME(mime, fileName)
	safeName := media.SafeFileName(fileName, 0, normMIME)

	u := uploader.NewUploader(api).WithThreads(4)
	inputFile, err := u.FromPath(ctx, filePath)
	if err != nil {
		return media.File{}, fmt.Errorf("mtproto upload file: %w", err)
	}

	var rndBuf [8]byte
	_, _ = rand.Read(rndBuf[:])
	randomID := int64(binary.LittleEndian.Uint64(rndBuf[:]))

	upd, err := api.MessagesSendMedia(ctx, &tg.MessagesSendMediaRequest{
		Peer: &tg.InputPeerChannel{
			ChannelID:  in.ChannelID,
			AccessHash: in.AccessHash,
		},
		Media: &tg.InputMediaUploadedDocument{
			File:     inputFile,
			MimeType: normMIME,
			Attributes: []tg.DocumentAttributeClass{
				&tg.DocumentAttributeFilename{FileName: safeName},
				&tg.DocumentAttributeVideo{SupportsStreaming: true},
			},
		},
		Message:  caption,
		RandomID: randomID,
	})
	if err != nil {
		if isChannelAccessTGError(err) {
			b.invalidate(channelID, 0)
			return media.File{}, fmt.Errorf("%w: %v", ErrChannelAccess, err)
		}
		return media.File{}, fmt.Errorf("messages.sendMedia: %w", err)
	}

	msgID := extractSentChannelMsgID(upd, channelID)
	if msgID <= 0 {
		return media.File{}, fmt.Errorf("could not determine uploaded message ID in channel %d", channelID)
	}

	inspected, err := b.inspectWithInput(ctx, api, in, channelID, msgID)
	if err != nil {
		return media.File{}, err
	}
	if !inspected.Exists || !inspected.IsVideo || inspected.File == nil {
		return media.File{}, fmt.Errorf("uploaded message %d is not a valid streamable video", msgID)
	}
	return *inspected.File, nil
}

func extractSentChannelMsgID(upd tg.UpdatesClass, channelID int64) int {
	scanList := func(list []tg.UpdateClass) int {
		for _, u := range list {
			switch v := u.(type) {
			case *tg.UpdateNewChannelMessage:
				if m, ok := v.Message.(*tg.Message); ok {
					if peer, ok := m.PeerID.(*tg.PeerChannel); ok && peer.ChannelID == channelID {
						return m.ID
					}
				}
			case *tg.UpdateMessageID:
				if v.ID > 0 {
					return v.ID
				}
			}
		}
		return 0
	}
	switch u := upd.(type) {
	case *tg.Updates:
		return scanList(u.Updates)
	case *tg.UpdatesCombined:
		return scanList(u.Updates)
	case *tg.UpdateShortSentMessage:
		return u.ID
	}
	return 0
}
