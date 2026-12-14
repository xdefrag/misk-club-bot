package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad(t *testing.T) {
	base := map[string]string{
		"MISK_ENV":           "test",
		"TELEGRAM_BOT_TOKEN": "token",
	}

	tests := []struct {
		name    string
		env     map[string]string
		wantErr string
		check   func(t *testing.T, cfg *Config)
	}{
		{
			name: "minimal test config",
			env:  base,
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, "test", cfg.Env)
				assert.Equal(t, "./data", cfg.DataDir)
				assert.Equal(t, ":8080", cfg.ListenAddr)
				assert.Equal(t, "info", cfg.LogLevel)
			},
		},
		{
			name:    "missing environment",
			env:     map[string]string{"TELEGRAM_BOT_TOKEN": "token"},
			wantErr: "MISK_ENV",
		},
		{
			name:    "unknown environment",
			env:     map[string]string{"MISK_ENV": "staging", "TELEGRAM_BOT_TOKEN": "token"},
			wantErr: "MISK_ENV",
		},
		{
			name:    "missing token",
			env:     map[string]string{"MISK_ENV": "test"},
			wantErr: "TELEGRAM_BOT_TOKEN",
		},
		{
			name:    "production without allow flag",
			env:     map[string]string{"MISK_ENV": "production", "TELEGRAM_BOT_TOKEN": "token", "MISK_PUBLIC_URL": "https://misk.club"},
			wantErr: "MISK_ALLOW_PRODUCTION",
		},
		{
			name: "production with allow flag",
			env: map[string]string{
				"MISK_ENV":              "production",
				"MISK_ALLOW_PRODUCTION": "yes",
				"TELEGRAM_BOT_TOKEN":    "token",
				"MISK_PUBLIC_URL":       "https://misk.club/",
			},
			check: func(t *testing.T, cfg *Config) {
				assert.True(t, cfg.AllowProduction)
				assert.Equal(t, "https://misk.club", cfg.PublicURL)
			},
		},
		{
			name:    "production without public url",
			env:     map[string]string{"MISK_ENV": "production", "MISK_ALLOW_PRODUCTION": "yes", "TELEGRAM_BOT_TOKEN": "token"},
			wantErr: "MISK_PUBLIC_URL",
		},
		{
			name: "invalid log level",
			env: map[string]string{
				"MISK_ENV":           "test",
				"TELEGRAM_BOT_TOKEN": "token",
				"MISK_LOG_LEVEL":     "warn",
			},
			wantErr: "MISK_LOG_LEVEL",
		},
		{
			name: "invalid chat id",
			env: map[string]string{
				"MISK_ENV":           "test",
				"TELEGRAM_BOT_TOKEN": "token",
				"CLUB_CHAT_ID":       "abc",
			},
			wantErr: "CLUB_CHAT_ID",
		},
		{
			name: "ids and level",
			env: map[string]string{
				"MISK_ENV":           "test",
				"TELEGRAM_BOT_TOKEN": "token",
				"CLUB_CHAT_ID":       "-100",
				"CLUB_CHANNEL_ID":    "-200",
				"MISK_LOG_LEVEL":     "debug",
			},
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, int64(-100), cfg.ClubChatID)
				assert.Equal(t, int64(-200), cfg.ClubChannelID)
				assert.Equal(t, "debug", cfg.LogLevel)
			},
		},
		{
			name: "positive client ids are normalized for bot api",
			env: map[string]string{
				"MISK_ENV":           "test",
				"TELEGRAM_BOT_TOKEN": "token",
				"CLUB_CHAT_ID":       "5727124138",
				"CLUB_CHANNEL_ID":    "6085585575",
			},
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, int64(-1005727124138), cfg.ClubChatID)
				assert.Equal(t, int64(-1006085585575), cfg.ClubChannelID)
			},
		},
		{
			name: "bot api ids are kept as is",
			env: map[string]string{
				"MISK_ENV":           "test",
				"TELEGRAM_BOT_TOKEN": "token",
				"CLUB_CHAT_ID":       "-1005727124138",
				"CLUB_CHANNEL_ID":    "-1006085585575",
			},
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, int64(-1005727124138), cfg.ClubChatID)
				assert.Equal(t, int64(-1006085585575), cfg.ClubChannelID)
			},
		},
		{
			name: "webhook mode requires public url",
			env: map[string]string{
				"MISK_ENV":            "test",
				"TELEGRAM_BOT_TOKEN":  "token",
				"MISK_TELEGRAM_MODE":  "webhook",
				"MISK_WEBHOOK_SECRET": "secret_1",
			},
			wantErr: "MISK_PUBLIC_URL",
		},
		{
			name: "webhook mode requires secret",
			env: map[string]string{
				"MISK_ENV":           "test",
				"TELEGRAM_BOT_TOKEN": "token",
				"MISK_PUBLIC_URL":    "https://misk.club",
				"MISK_TELEGRAM_MODE": "webhook",
			},
			wantErr: "MISK_WEBHOOK_SECRET",
		},
		{
			name: "webhook mode rejects invalid secret",
			env: map[string]string{
				"MISK_ENV":            "test",
				"TELEGRAM_BOT_TOKEN":  "token",
				"MISK_PUBLIC_URL":     "https://misk.club",
				"MISK_TELEGRAM_MODE":  "webhook",
				"MISK_WEBHOOK_SECRET": "not allowed!",
			},
			wantErr: "MISK_WEBHOOK_SECRET",
		},
		{
			name: "webhook mode builds the callback url",
			env: map[string]string{
				"MISK_ENV":            "test",
				"TELEGRAM_BOT_TOKEN":  "token",
				"MISK_PUBLIC_URL":     "https://misk.club/",
				"MISK_TELEGRAM_MODE":  "webhook",
				"MISK_WEBHOOK_SECRET": "secret_1",
			},
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, "webhook", cfg.TelegramMode)
				assert.Equal(t, "https://misk.club/telegram/webhook", cfg.WebhookURL())
			},
		},
		{
			name: "polling is the default mode",
			env: map[string]string{
				"MISK_ENV":           "test",
				"TELEGRAM_BOT_TOKEN": "token",
			},
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, "polling", cfg.TelegramMode)
				assert.Empty(t, cfg.WebhookURL())
			},
		},
		{
			name: "unknown telegram mode is rejected",
			env: map[string]string{
				"MISK_ENV":           "test",
				"TELEGRAM_BOT_TOKEN": "token",
				"MISK_TELEGRAM_MODE": "carrier-pigeon",
			},
			wantErr: "MISK_TELEGRAM_MODE",
		},
		{
			name: "client ids with spaces are trimmed",
			env: map[string]string{
				"MISK_ENV":           "test",
				"TELEGRAM_BOT_TOKEN": "token",
				"CLUB_CHAT_ID":       " 5727124138 ",
				"CLUB_CHANNEL_ID":    " -1006085585575 ",
			},
			check: func(t *testing.T, cfg *Config) {
				assert.Equal(t, int64(-1005727124138), cfg.ClubChatID)
				assert.Equal(t, int64(-1006085585575), cfg.ClubChannelID)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getenv := func(key string) string { return tt.env[key] }
			cfg, err := load(getenv)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			tt.check(t, cfg)
		})
	}
}
