package bot

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"strings"

	"github.com/go-telegram/bot/models"
	_ "golang.org/x/image/webp"

	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/poster"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
)

const (
	maxPosterUpload = 10 << 20
	// Предел декодирования: файл в 10 МБ может развернуться в гигабайты пикселей.
	maxPosterSide   = 8000
	maxPosterPixels = 40_000_000
	// Ограничения sendPhoto в Telegram.
	maxTelegramSideSum = 10000
	maxTelegramRatio   = 20
)

// posterDimensionsOK проверяет размер картинки до полного декодирования.
func posterDimensionsOK(role string, width, height int) bool {
	if width <= 0 || height <= 0 || width > maxPosterSide || height > maxPosterSide || width*height > maxPosterPixels {
		return false
	}
	if role != store.PosterRoleTelegram {
		return true
	}
	long, short := max(width, height), min(width, height)
	return width+height <= maxTelegramSideSum && long <= short*maxTelegramRatio
}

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
		// MIME от клиента бывает пустым или неточным: отсекаем только явно не картинки,
		// а формат определяем по содержимому.
		if declared := strings.ToLower(strings.TrimSpace(doc.MimeType)); declared != "" && !strings.HasPrefix(declared, "image/") {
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
		mimeType = http.DetectContentType(data)
		if mimeType != "image/png" && mimeType != "image/jpeg" && mimeType != "image/webp" {
			s.sendInputKey(ctx, user.ID, "bot.meeting.poster_format_error", nil)
			return nil
		}
		cfg, _, decodeErr := image.DecodeConfig(bytes.NewReader(data))
		if decodeErr != nil {
			s.sendInputKey(ctx, user.ID, "bot.meeting.poster_format_error", nil)
			return nil
		}
		if !posterDimensionsOK(role, cfg.Width, cfg.Height) {
			s.sendInputKey(ctx, user.ID, "bot.meeting.poster_dimensions_error", nil)
			return nil
		}
		if _, _, decodeErr := image.Decode(bytes.NewReader(data)); decodeErr != nil {
			s.sendInputKey(ctx, user.ID, "bot.meeting.poster_format_error", nil)
			return nil
		}
		width, height = int64(cfg.Width), int64(cfg.Height)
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

	ensured, err := s.ensureTelegramPoster(ctx, m)
	if err != nil {
		s.failDB(ctx, "ensure_telegram_poster", err)
		s.sendCommonErrorCause(ctx, user.ID, err)
		return nil
	}
	if role == store.PosterRoleSite && isAssembledPoster(ensured) {
		if _, err := s.tg.SendPhoto(ctx, user.ID, telegram.Photo{
			Data:     ensured.Data,
			Filename: filenameFor(ensured),
		}, ""); err != nil {
			s.failTelegram(ctx, "send_poster_preview", err)
		}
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

func isAutoPoster(p store.PosterAsset) bool {
	return p.Source == "placeholder" || p.RenderKey != ""
}

func isAssembledPoster(p store.PosterAsset) bool {
	return p.Role == store.PosterRoleTelegram && p.Source == "uploaded" && p.RenderKey != ""
}

func telegramPosterMeta(m store.Meeting) poster.Meta {
	start := meetingStart(m)
	weekdays := [...]string{"ВС", "ПН", "ВТ", "СР", "ЧТ", "ПТ", "СБ"}
	return poster.Meta{
		Title:   m.Title,
		Weekday: weekdays[int(start.Weekday())],
		Date:    start.Format("02.01"),
		Time:    start.Format("15:04"),
		Place:   m.Place,
	}
}

// ensureTelegramPoster подбирает афишу для Telegram по текущим ролям.
func (s *Service) ensureTelegramPoster(ctx context.Context, m store.Meeting) (store.PosterAsset, error) {
	current, err := s.store.TelegramPoster(ctx, m.ID)
	if err != nil && !store.ErrNoRows(err) {
		return store.PosterAsset{}, err
	}
	hasCurrent := err == nil

	// Ручная афиша для Telegram главнее собранной.
	if hasCurrent && current.Role == store.PosterRoleTelegram && current.Source == "uploaded" && current.RenderKey == "" {
		return current, nil
	}

	site, siteErr := s.store.SitePoster(ctx, m.ID)
	if siteErr != nil && !store.ErrNoRows(siteErr) {
		return store.PosterAsset{}, siteErr
	}
	if siteErr == nil && site.Role == store.PosterRoleSite && strings.TrimSpace(m.Title) != "" {
		meta := telegramPosterMeta(m)
		key := poster.RenderKey(site.ID, meta, poster.TelegramPosterVersion)
		if hasCurrent && current.Role == store.PosterRoleTelegram && current.Source == "uploaded" && current.RenderKey == key {
			return current, nil
		}
		cfg, _, cfgErr := image.DecodeConfig(bytes.NewReader(site.Data))
		if cfgErr != nil {
			return store.PosterAsset{}, fmt.Errorf("decode illustration config: %w", cfgErr)
		}
		if !posterDimensionsOK(store.PosterRoleSite, cfg.Width, cfg.Height) {
			return store.PosterAsset{}, fmt.Errorf("illustration %dx%d exceeds limits", cfg.Width, cfg.Height)
		}
		illustration, _, decodeErr := image.Decode(bytes.NewReader(site.Data))
		if decodeErr != nil {
			return store.PosterAsset{}, fmt.Errorf("decode illustration: %w", decodeErr)
		}
		data, renderErr := poster.RenderTelegram(illustration, meta)
		if renderErr != nil {
			return store.PosterAsset{}, renderErr
		}
		asset, replaceErr := s.store.ReplacePoster(ctx, m.ID, store.PosterAsset{
			Role:      store.PosterRoleTelegram,
			Source:    "uploaded",
			MimeType:  "image/png",
			Data:      data,
			Width:     1080,
			Height:    1350,
			RenderKey: key,
		}, store.AuditEntry{})
		if replaceErr != nil {
			return store.PosterAsset{}, replaceErr
		}
		return asset, nil
	}

	if _, bothErr := s.store.BothPoster(ctx, m.ID); bothErr == nil {
		if hasCurrent && current.Role == store.PosterRoleTelegram && isAutoPoster(current) {
			if removeErr := s.store.RemoveCurrentPoster(ctx, m.ID, store.PosterRoleTelegram, store.AuditEntry{}); removeErr != nil {
				return store.PosterAsset{}, removeErr
			}
		}
		return s.store.TelegramPoster(ctx, m.ID)
	} else if !store.ErrNoRows(bothErr) {
		return store.PosterAsset{}, bothErr
	}

	key := poster.PlaceholderKey(m.LocalDate, m.LocalTime)
	if hasCurrent && current.Role == store.PosterRoleTelegram && current.Source == "placeholder" && current.RenderKey == key {
		return current, nil
	}
	imageData, genErr := poster.Generate(meetingStart(m))
	if genErr != nil {
		return store.PosterAsset{}, genErr
	}
	asset, replaceErr := s.store.ReplacePoster(ctx, m.ID, store.PosterAsset{
		Role:      store.PosterRoleTelegram,
		Source:    "placeholder",
		MimeType:  "image/png",
		Data:      imageData,
		Width:     1080,
		Height:    1080,
		RenderKey: key,
	}, store.AuditEntry{})
	if replaceErr != nil {
		return store.PosterAsset{}, replaceErr
	}
	return asset, nil
}
