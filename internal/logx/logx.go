// Package logx хранит журнал запроса в контексте и записывает ошибки.
package logx

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime"
	"time"
)

type key struct{}

// Store сохраняет запись об ошибке в базе.
type Store interface {
	LogError(ctx context.Context, operation string, err error, details map[string]any) (int64, error)
}

// NewLogger создаёт журнал в формате JSON с позицией в коде.
func NewLogger(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level, AddSource: true}))
}

// ParseLevel переводит значение MISK_LOG_LEVEL в уровень журнала.
func ParseLevel(value string) (slog.Level, error) {
	switch value {
	case "", "info":
		return slog.LevelInfo, nil
	case "debug":
		return slog.LevelDebug, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("MISK_LOG_LEVEL must be debug, info or error")
	}
}

// Setup настраивает общий журнал приложения.
func Setup(value string) error {
	level, err := ParseLevel(value)
	if err != nil {
		return err
	}
	slog.SetDefault(NewLogger(os.Stdout, level))
	return nil
}

// With сохраняет журнал запроса в контексте.
func With(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, key{}, logger)
}

// From возвращает журнал запроса или общий журнал приложения.
func From(ctx context.Context) *slog.Logger {
	if logger, ok := ctx.Value(key{}).(*slog.Logger); ok {
		return logger
	}
	return slog.Default()
}

// Error пишет запись уровня Error; позицией будет строка вызывающего кода.
func Error(ctx context.Context, msg string, attrs ...any) {
	errorAt(ctx, 3, msg, attrs...)
}

func errorAt(ctx context.Context, skip int, msg string, attrs ...any) {
	var pcs [1]uintptr
	runtime.Callers(skip, pcs[:])
	r := slog.NewRecord(time.Now(), slog.LevelError, msg, pcs[0])
	r.Add(attrs...)
	_ = From(ctx).Handler().Handle(ctx, r)
}

// Fail записывает ошибку в базу и в журнал и возвращает идентификатор записи.
func Fail(ctx context.Context, st Store, operation string, err error, attrs ...any) int64 {
	var errorID int64
	if st != nil {
		if id, logErr := st.LogError(ctx, operation, err, attrsMap(attrs)); logErr == nil {
			errorID = id
		}
	}
	fields := make([]any, 0, len(attrs)+4)
	fields = append(fields, "error", err.Error())
	if errorID != 0 {
		fields = append(fields, "error_id", errorID)
	}
	fields = append(fields, attrs...)
	errorAt(ctx, 3, operation, fields...)
	return errorID
}

func attrsMap(attrs []any) map[string]any {
	m := make(map[string]any, len(attrs)/2)
	for i := 0; i+1 < len(attrs); i += 2 {
		k, ok := attrs[i].(string)
		if !ok {
			continue
		}
		m[k] = attrs[i+1]
	}
	return m
}
