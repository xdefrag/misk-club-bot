package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/urfave/cli/v3"

	"misk-club-bot/internal/bot"
	"misk-club-bot/internal/config"
	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/site"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
	"misk-club-bot/internal/texts"
)

func main() {
	if err := logx.Setup(os.Getenv("MISK_LOG_LEVEL")); err != nil {
		_ = logx.Setup("info")
		logx.Error(context.Background(), "app.failed", "request_id", "app", "error", err)
		os.Exit(1)
	}
	cmd := &cli.Command{
		Name:   "misk",
		Usage:  "Институт Мискатоник: бот и сайт",
		Action: runServe,
		Commands: []*cli.Command{
			{Name: "serve", Usage: "запустить бота и сайт", Action: runServe},
			{Name: "backup", Usage: "создать резервную копию базы", ArgsUsage: "<файл>", Action: runBackup},
			{Name: "healthcheck", Usage: "проверить, что приложение отвечает", Action: runHealthcheck},
			{
				Name:  "archive",
				Usage: "операции с архивом встреч",
				Commands: []*cli.Command{
					{
						Name:      "import",
						Usage:     "импортировать архив встреч из каталога",
						ArgsUsage: "<каталог>",
						Flags: []cli.Flag{
							&cli.BoolFlag{
								Name:  "skip-posters",
								Usage: "не загружать афиши, только тексты",
							},
						},
						Action: runArchiveImport,
					},
				},
			},
		},
	}
	if err := cmd.Run(context.Background(), os.Args); err != nil {
		logx.Error(context.Background(), "app.failed", "request_id", "app", "error", err)
		os.Exit(1)
	}
}

func runServe(ctx context.Context, _ *cli.Command) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if cfg.ClubChatID == 0 || cfg.ClubChannelID == 0 {
		logx.From(ctx).Info("app.club_ids_missing",
			"request_id", "app",
			"club_chat_id", cfg.ClubChatID,
			"club_channel_id", cfg.ClubChannelID,
		)
	}

	st, err := store.Open(ctx, cfg.DataDir)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	textsService := texts.New(st)
	if err := textsService.ValidateAll(ctx); err != nil {
		logx.Fail(ctx, st, "template.render_failed", err, "request_id", "app", "template_key", "startup")
		return err
	}

	tg, err := telegram.New(cfg.BotToken, cfg.ClubChatID, cfg.ClubChannelID, func(ctx context.Context, chatID int64, operation string) {
		logx.Fail(ctx, st, "environment.guard_rejected", fmt.Errorf("send to chat %d is not allowed", chatID), "chat_id", chatID, "operation", operation)
	})
	if err != nil {
		return err
	}

	botService := bot.New(st, textsService, tg, cfg.ClubChatID, cfg.ClubChannelID)
	botService.Install(tg)

	botUsername, err := tg.GetMe(ctx)
	if err != nil {
		logx.Fail(ctx, st, "telegram.request_failed", err, "request_id", "app", "operation", "get_me")
		return err
	}
	botService.SetBotUsername(botUsername)

	if err := botService.ProcessPending(ctx); err != nil {
		logx.Fail(ctx, st, "database.request_failed", err, "request_id", "app", "operation", "process_pending")
	}

	siteServer, err := site.New(st, textsService, site.Options{
		Env:         cfg.Env,
		PublicURL:   cfg.PublicURL,
		BotUsername: botUsername,
	}, site.MiniAppDependencies{
		Verifier:   site.NewInitDataVerifier(cfg.BotToken, time.Now),
		Membership: tg,
		ChatID:     cfg.ClubChatID,
		ChannelID:  cfg.ClubChannelID,
	})
	if err != nil {
		return err
	}

	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           siteServer.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          log.New(io.Discard, "", 0),
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		tg.Start(ctx)
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		botService.RunScheduler(ctx)
	}()

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- httpServer.ListenAndServe()
	}()

	logx.From(ctx).Info("app.started",
		"request_id", "app",
		"env", cfg.Env,
		"bot_username", botUsername,
		"listen_addr", cfg.ListenAddr,
	)

	select {
	case <-ctx.Done():
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logx.Fail(ctx, st, "http.server_failed", err, "request_id", "app")
			stop()
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logx.Fail(shutdownCtx, st, "http.server_shutdown_failed", err, "request_id", "app")
	}
	wg.Wait()

	logx.From(context.Background()).Info("app.stopped",
		"request_id", "app",
		"env", cfg.Env,
		"bot_username", botUsername,
		"listen_addr", cfg.ListenAddr,
	)
	return nil
}

func runBackup(ctx context.Context, cmd *cli.Command) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	path := cmd.Args().First()
	if path == "" {
		return fmt.Errorf("backup file path is required")
	}
	st, err := store.Open(ctx, cfg.DataDir)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	return st.Backup(ctx, path)
}

func runHealthcheck(ctx context.Context, cmd *cli.Command) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	addr := cfg.ListenAddr
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	url := "http://" + addr + "/healthz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck returned %s", resp.Status)
	}
	return nil
}
