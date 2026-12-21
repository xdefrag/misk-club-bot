// Package store хранит SQLite, миграции и все SQL-запросы приложения.
package store

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Store — обёртка над соединением с базой.
type Store struct {
	db *sqlx.DB
}

// Open открывает базу, применяет миграции и возвращает хранилище.
func Open(ctx context.Context, dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	path := filepath.Join(dataDir, "misk.db")
	dsn := "file:" + path + "?_journal_mode=WAL&_busy_timeout=5000&_foreign_keys=1&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	if err := Migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate database: %w", err)
	}
	return &Store{db: sqlx.NewDb(db, "sqlite")}, nil
}

// Close закрывает базу.
func (s *Store) Close() error {
	return s.db.Close()
}

// Ping проверяет доступность базы.
func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// Backup создаёт резервную копию базы.
func (s *Store) Backup(ctx context.Context, path string) error {
	//nolint:forbidigo // VACUUM INTO is a SQLite maintenance command, not a query built with Squirrel.
	_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", path)
	return err
}

// Migrate применяет встроенные SQL-миграции.
func Migrate(ctx context.Context, db *sql.DB) error {
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, sub)
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

type reader interface {
	GetContext(ctx context.Context, dest any, query string, args ...any) error
	SelectContext(ctx context.Context, dest any, query string, args ...any) error
}

func getSelect(ctx context.Context, db reader, dest any, builder squirrel.SelectBuilder) error {
	query, args, err := builder.PlaceholderFormat(squirrel.Question).ToSql()
	if err != nil {
		return err
	}
	//nolint:forbidigo // The helper accepts a Squirrel SelectBuilder and executes its generated query.
	return db.GetContext(ctx, dest, query, args...)
}

func selectSelect(ctx context.Context, db reader, dest any, builder squirrel.SelectBuilder) error {
	query, args, err := builder.PlaceholderFormat(squirrel.Question).ToSql()
	if err != nil {
		return err
	}
	//nolint:forbidigo // The helper accepts a Squirrel SelectBuilder and executes its generated query.
	return db.SelectContext(ctx, dest, query, args...)
}

// execSQL выполняет INSERT/UPDATE/DELETE, построенный через Squirrel.
// Это единственное место, где разрешён прямой вызов ExecContext, кроме VACUUM INTO.
func execSQL(ctx context.Context, db execer, q squirrel.Sqlizer) (sql.Result, error) {
	query, args, err := q.ToSql()
	if err != nil {
		return nil, err
	}
	//nolint:forbidigo // The helper executes a Squirrel-built statement.
	return db.ExecContext(ctx, query, args...)
}

// inTx выполняет fn в транзакции и фиксирует изменения только при успехе.
func (s *Store) inTx(ctx context.Context, fn func(tx *sqlx.Tx) error) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// insertRow вставляет строку и возвращает идентификатор.
func insertRow(ctx context.Context, db execer, table string, row map[string]any) (int64, error) {
	res, err := execSQL(ctx, db, squirrel.Insert(table).SetMap(row))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// updateRow изменяет строку с заданным идентификатором.
func updateRow(ctx context.Context, db execer, table string, id int64, changes map[string]any) error {
	return updateRowBy(ctx, db, table, "id", id, changes)
}

// updateRowBy изменяет строку по значению указанного ключевого столбца.
func updateRowBy(ctx context.Context, db execer, table, keyColumn string, key any, changes map[string]any) error {
	_, err := execSQL(ctx, db, squirrel.Update(table).SetMap(changes).Where(squirrel.Eq{keyColumn: key}))
	return err
}

// LogError сохраняет запись об ошибке и возвращает её идентификатор.
func (s *Store) LogError(ctx context.Context, operation string, err error, details map[string]any) (int64, error) {
	if details == nil {
		details = map[string]any{}
	}
	encoded, marshalErr := json.Marshal(details)
	if marshalErr != nil {
		encoded = []byte("{}")
	}
	return insertRow(ctx, s.db, "error_entry", map[string]any{
		"at":        time.Now().Unix(),
		"operation": operation,
		"message":   err.Error(),
		"context":   string(encoded),
	})
}
