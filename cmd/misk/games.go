package main

import (
	"context"
	"fmt"
	"os"

	"github.com/urfave/cli/v3"

	"misk-club-bot/internal/config"
	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/persona"
	"misk-club-bot/internal/store"
)

func runGamesImport(ctx context.Context, cmd *cli.Command) error {
	path := cmd.Args().First()
	if path == "" {
		return fmt.Errorf("game content file is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read game content: %w", err)
	}
	personas, err := persona.Builtin()
	if err != nil {
		return err
	}
	content, err := store.ParseGameContent(data, personas)
	if err != nil {
		return err
	}

	st, err := store.Open(ctx, config.LoadDataDir())
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	created, updated, err := st.ImportGameContent(ctx, content)
	if err != nil {
		return fmt.Errorf("import game content: %w", err)
	}
	logx.From(ctx).Info("games.imported", "game", content.Game, "created", created, "updated", updated)
	return nil
}
