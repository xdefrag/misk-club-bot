// Package config читает и проверяет переменные окружения приложения.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config содержит все настройки запуска.
type Config struct {
	Env             string
	AllowProduction bool
	BotToken        string
	ClubChatID      int64
	ClubChannelID   int64
	DataDir         string
	ListenAddr      string
	PublicURL       string
	LogLevel        string
}

// Load читает конфигурацию из переменных окружения.
func Load() (*Config, error) {
	return load(os.Getenv)
}

// LoadDataDir возвращает каталог базы для команд, которым не нужен Telegram.
func LoadDataDir() string {
	if dir := strings.TrimSpace(os.Getenv("MISK_DATA_DIR")); dir != "" {
		return dir
	}
	return "./data"
}

func load(getenv func(string) string) (*Config, error) {
	cfg := &Config{
		Env:             strings.TrimSpace(getenv("MISK_ENV")),
		BotToken:        strings.TrimSpace(getenv("TELEGRAM_BOT_TOKEN")),
		DataDir:         strings.TrimSpace(getenv("MISK_DATA_DIR")),
		ListenAddr:      strings.TrimSpace(getenv("MISK_LISTEN_ADDR")),
		PublicURL:       strings.TrimRight(strings.TrimSpace(getenv("MISK_PUBLIC_URL")), "/"),
		LogLevel:        strings.ToLower(strings.TrimSpace(getenv("MISK_LOG_LEVEL"))),
		AllowProduction: strings.TrimSpace(getenv("MISK_ALLOW_PRODUCTION")) == "yes",
	}
	if cfg.DataDir == "" {
		cfg.DataDir = "./data"
	}
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = ":8080"
	}
	if cfg.LogLevel == "" {
		cfg.LogLevel = "info"
	}

	switch cfg.Env {
	case "test", "production":
	default:
		return nil, fmt.Errorf("MISK_ENV must be test or production")
	}
	if cfg.Env == "production" && !cfg.AllowProduction {
		return nil, fmt.Errorf("MISK_ENV=production requires MISK_ALLOW_PRODUCTION=yes")
	}
	if cfg.Env == "production" && cfg.PublicURL == "" {
		return nil, fmt.Errorf("MISK_PUBLIC_URL is required in production")
	}
	if cfg.BotToken == "" {
		return nil, fmt.Errorf("TELEGRAM_BOT_TOKEN is required")
	}

	var err error
	if cfg.ClubChatID, err = parseClubID(getenv("CLUB_CHAT_ID")); err != nil {
		return nil, fmt.Errorf("CLUB_CHAT_ID: %w", err)
	}
	if cfg.ClubChannelID, err = parseClubID(getenv("CLUB_CHANNEL_ID")); err != nil {
		return nil, fmt.Errorf("CLUB_CHANNEL_ID: %w", err)
	}

	switch cfg.LogLevel {
	case "debug", "info", "error":
	default:
		return nil, fmt.Errorf("MISK_LOG_LEVEL must be debug, info or error")
	}

	return cfg, nil
}

// parseClubID принимает идентификатор в том виде, как его показывает клиент
// Telegram. Для супергрупп и каналов клиент часто показывает положительный
// внутренний ID, а Bot API требует отрицательный ID с префиксом -100.
func parseClubID(raw string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid identifier %q", raw)
	}
	if id > 0 {
		normalized, normalizeErr := strconv.ParseInt("-100"+strconv.FormatInt(id, 10), 10, 64)
		if normalizeErr != nil {
			return 0, fmt.Errorf("invalid identifier %q", raw)
		}
		return normalized, nil
	}
	return id, nil
}
