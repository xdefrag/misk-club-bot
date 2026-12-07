package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/urfave/cli/v3"

	"misk-club-bot/internal/config"
	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/texts"
)

type archiveManifest struct {
	Meetings []archiveMeeting `json:"meetings"`
}

type archiveMeeting struct {
	Date        string   `json:"date"`
	Time        string   `json:"time"`
	Place       string   `json:"place"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Topics      []string `json:"topics"`
	Poster      string   `json:"poster"`
}

func runArchiveImport(ctx context.Context, cmd *cli.Command) error {
	dir := cmd.Args().First()
	if dir == "" {
		return fmt.Errorf("archive directory is required")
	}
	manifest, err := readArchiveManifest(dir)
	if err != nil {
		return err
	}
	skipPosters := cmd.Bool("skip-posters")

	st, err := store.Open(ctx, config.LoadDataDir())
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	logger := logx.From(ctx)
	created, updated := 0, 0
	for _, item := range manifest.Meetings {
		meeting, topics, err := archiveMeetingRecord(item)
		if err != nil {
			return fmt.Errorf("meeting %s: %w", item.Date, err)
		}
		var poster *store.PosterAsset
		if !skipPosters && item.Poster != "" {
			poster, err = readArchivePoster(dir, item.Poster)
			if err != nil {
				return fmt.Errorf("meeting %s: %w", item.Date, err)
			}
		}
		wasCreated, err := st.ImportArchiveMeeting(ctx, meeting, topics, poster)
		if err != nil {
			return fmt.Errorf("meeting %s: %w", item.Date, err)
		}
		event := "archive.updated"
		if wasCreated {
			event = "archive.imported"
			created++
		} else {
			updated++
		}
		logger.Info(event, "slug", meeting.Slug, "poster", poster != nil)
	}
	logger.Info("archive.finished", "created", created, "updated", updated)
	return nil
}

func readArchiveManifest(dir string) (archiveManifest, error) {
	path := filepath.Join(dir, "meetings.json")
	file, err := os.Open(path)
	if err != nil {
		return archiveManifest{}, fmt.Errorf("open archive manifest: %w", err)
	}
	defer func() { _ = file.Close() }()

	var manifest archiveManifest
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return archiveManifest{}, fmt.Errorf("decode archive manifest: %w", err)
	}
	if len(manifest.Meetings) == 0 {
		return archiveManifest{}, fmt.Errorf("archive manifest is empty")
	}
	slugs := make(map[string]bool, len(manifest.Meetings))
	for _, item := range manifest.Meetings {
		if slugs[item.Date] {
			return archiveManifest{}, fmt.Errorf("duplicate meeting date %q", item.Date)
		}
		slugs[item.Date] = true
	}
	return manifest, nil
}

func archiveMeetingRecord(item archiveMeeting) (store.Meeting, []string, error) {
	date, err := time.Parse("2006-01-02", item.Date)
	if err != nil {
		return store.Meeting{}, nil, fmt.Errorf("invalid date %q", item.Date)
	}
	clock, err := time.Parse("15:04", item.Time)
	if err != nil {
		return store.Meeting{}, nil, fmt.Errorf("invalid time %q", item.Time)
	}
	place := strings.TrimSpace(item.Place)
	if place == "" {
		return store.Meeting{}, nil, fmt.Errorf("place is required")
	}
	start, err := time.ParseInLocation("2006-01-02 15:04", item.Date+" "+item.Time, texts.Location())
	if err != nil {
		return store.Meeting{}, nil, fmt.Errorf("invalid datetime: %w", err)
	}
	topics := make([]string, 0, len(item.Topics))
	for _, topic := range item.Topics {
		topic = strings.TrimSpace(topic)
		if topic == "" {
			return store.Meeting{}, nil, fmt.Errorf("empty topic")
		}
		topics = append(topics, topic)
	}
	return store.Meeting{
		Slug:        date.Format("2006-01-02"),
		StartsAt:    start.Unix(),
		LocalDate:   date.Format("2006-01-02"),
		LocalTime:   clock.Format("15:04"),
		TZ:          "Europe/Belgrade",
		Place:       place,
		Title:       strings.TrimSpace(item.Title),
		Description: strings.TrimSpace(item.Description),
		Status:      "scheduled",
		Source:      "manual",
	}, topics, nil
}

func readArchivePoster(dir, name string) (*store.PosterAsset, error) {
	if filepath.Base(name) != name {
		return nil, fmt.Errorf("poster name must be a file name, got %q", name)
	}
	data, err := os.ReadFile(filepath.Join(dir, "posters", name))
	if err != nil {
		return nil, fmt.Errorf("read poster %q: %w", name, err)
	}
	mimeType := http.DetectContentType(data)
	if !strings.HasPrefix(mimeType, "image/") {
		return nil, fmt.Errorf("poster %q is not an image: %s", name, mimeType)
	}
	return &store.PosterAsset{MimeType: mimeType, Data: data}, nil
}
