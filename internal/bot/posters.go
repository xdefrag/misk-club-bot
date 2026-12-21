package bot

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strings"

	"github.com/go-telegram/bot/models"
	_ "golang.org/x/image/webp"

	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/poster"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
)

const maxPosterUpload = 10 << 20

func (s *Service) uploadPoster(ctx context.Context, user models.User, meetingID int64, role string, msg *models.Message) error {
	who := actorFromUser(user)
	m, err := s.store.Meeting(ctx, meetingID)
	if err != nil {
		return fmt.Errorf("load meeting: %w", err)
	}
	if !s.ensureEditable(ctx, user.ID, m) {
		return nil
	}

	askKey := "bot.meeting.ask_poster"
	if role == store.PosterRoleTelegram {
		askKey = "bot.meeting.ask_tg_poster"
	}
	if len(msg.Photo) == 0 && msg.Document == nil {
		s.sendInputKey(ctx, user.ID, askKey, nil)
		return nil
	}

	var (
		data       []byte
		mimeType   string
		tgFileID   string
		width      int64
		height     int64
		compressed bool
	)
	switch {
	case len(msg.Photo) > 0:
		compressed = true
		var largest models.PhotoSize
		for _, size := range msg.Photo {
			if size.Width*size.Height > largest.Width*largest.Height {
				largest = size
			}
		}
		current, currentErr := s.posterForRole(ctx, meetingID, role)
		if currentErr == nil && current.TGFileID != "" && current.TGFileID == largest.FileID {
			s.finishAction(ctx, user.ID, meetingID)
			return nil
		}
		data, err = s.tg.DownloadFile(ctx, largest.FileID)
		if err != nil {
			s.failTelegram(ctx, "download_poster", err)
			s.sendCommonErrorCause(ctx, user.ID, err)
			return nil
		}
		if len(data) > maxPosterUpload {
			s.sendInputKey(ctx, user.ID, "bot.meeting.poster_size_error", nil)
			return nil
		}
		mimeType = "image/jpeg"
		tgFileID = largest.FileID
		width, height = int64(largest.Width), int64(largest.Height)
		if cfg, _, decodeErr := image.DecodeConfig(bytes.NewReader(data)); decodeErr == nil {
			width, height = int64(cfg.Width), int64(cfg.Height)
		}
	case msg.Document != nil:
		doc := msg.Document
		mimeType = strings.ToLower(strings.TrimSpace(doc.MimeType))
		if mimeType != "image/png" && mimeType != "image/jpeg" && mimeType != "image/webp" {
			s.sendInputKey(ctx, user.ID, "bot.meeting.poster_format_error", nil)
			return nil
		}
		if doc.FileSize > maxPosterUpload {
			s.sendInputKey(ctx, user.ID, "bot.meeting.poster_size_error", nil)
			return nil
		}
		data, err = s.tg.DownloadFile(ctx, doc.FileID)
		if err != nil {
			s.failTelegram(ctx, "download_poster", err)
			s.sendCommonErrorCause(ctx, user.ID, err)
			return nil
		}
		if len(data) > maxPosterUpload {
			s.sendInputKey(ctx, user.ID, "bot.meeting.poster_size_error", nil)
			return nil
		}
		img, _, decodeErr := image.Decode(bytes.NewReader(data))
		if decodeErr != nil {
			s.sendInputKey(ctx, user.ID, "bot.meeting.poster_format_error", nil)
			return nil
		}
		bounds := img.Bounds()
		width, height = int64(bounds.Dx()), int64(bounds.Dy())
	}

	asset, err := s.store.ReplacePoster(ctx, meetingID, store.PosterAsset{
		Role:     role,
		Source:   "uploaded",
		MimeType: mimeType,
		Data:     data,
		Width:    width,
		Height:   height,
		TGFileID: tgFileID,
	}, auditEntry(who, "meeting.poster_replaced", "poster", 0, map[string]any{
		"meeting_id": meetingID,
		"role":       role,
	}))
	if err != nil {
		return fmt.Errorf("replace poster: %w", err)
	}
	logx.From(ctx).Info("meeting.poster_replaced", "meeting_id", meetingID, "poster_id", asset.ID, "role", role)

	if compressed {
		s.sendKey(ctx, user.ID, "bot.meeting.poster_recompressed", nil, telegram.Markup{})
	}

	s.syncPublication(ctx, m, who, "")
	s.finishAction(ctx, user.ID, meetingID)
	return nil
}

func (s *Service) posterForRole(ctx context.Context, meetingID int64, role string) (store.PosterAsset, error) {
	if role == store.PosterRoleSite {
		return s.store.SitePoster(ctx, meetingID)
	}
	return s.store.TelegramPoster(ctx, meetingID)
}

// ensureTelegramPoster подбирает афишу для Telegram по текущим ролям.
func (s *Service) ensureTelegramPoster(ctx context.Context, m store.Meeting) (store.PosterAsset, error) {
	current, err := s.store.TelegramPoster(ctx, m.ID)
	if err == nil && current.Role == store.PosterRoleTelegram && current.Source == "uploaded" && current.RenderKey == "" {
		return current, nil
	}
	if err != nil && !store.ErrNoRows(err) {
		return store.PosterAsset{}, err
	}

	site, siteErr := s.store.SitePoster(ctx, m.ID)
	if siteErr != nil && !store.ErrNoRows(siteErr) {
		return store.PosterAsset{}, siteErr
	}
	if siteErr == nil && site.Role == store.PosterRoleBoth {
		if err == nil && current.Role == store.PosterRoleTelegram && (current.Source == "placeholder" || current.RenderKey != "") {
			if err := s.store.RemoveCurrentPoster(ctx, m.ID, store.PosterRoleTelegram, store.AuditEntry{}); err != nil {
				return store.PosterAsset{}, err
			}
		}
		return s.store.TelegramPoster(ctx, m.ID)
	}

	// Временная ветка до появления сборщика афиши: заглушка.
	imageData, err := poster.Generate(meetingStart(m))
	if err != nil {
		return store.PosterAsset{}, err
	}
	asset, err := s.store.ReplacePoster(ctx, m.ID, store.PosterAsset{
		Role:     store.PosterRoleTelegram,
		Source:   "placeholder",
		MimeType: "image/png",
		Data:     imageData,
	}, store.AuditEntry{})
	if err != nil {
		return store.PosterAsset{}, err
	}
	return asset, nil
}
