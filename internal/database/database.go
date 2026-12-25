// Copyright The Miniflux Authors. Modified by The sss Authors.
// SPDX-License-Identifier: Apache-2.0

// Package database opens the SQLite database and applies schema migrations.
package database

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"modernc.org/sqlite"

	"sss/internal/crypto"
)

func init() {
	// SQLite's built-in lower() only folds ASCII; match PostgreSQL's Unicode-aware lower().
	sqlite.MustRegisterDeterministicScalarFunction("lower", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		if s, ok := args[0].(string); ok {
			return strings.ToLower(s), nil
		}
		return args[0], nil
	})
	// sha256(x) returns the SHA-256 digest of a text or blob as a blob, for migrations that hash stored secrets.
	sqlite.MustRegisterDeterministicScalarFunction("sha256", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		switch v := args[0].(type) {
		case string:
			return crypto.HashToken(v), nil
		case []byte:
			return crypto.HashToken(string(v)), nil
		}
		return nil, nil
	})
}

// DB is a SQLite database with two connection pools. Write has a single
// connection, so writers wait in Go (database/sql hands a freed connection to a
// random waiter, not in order) instead of in SQLite's busy handler, which polls
// and lets a steady stream of short writes starve a waiting one. Read is
// query_only, so a write sent to it fails instead of bringing the contention back.
// In WAL mode readers never block on the writer.
type DB struct {
	Read, Write *sql.DB
}

// Close closes both pools.
func (db *DB) Close() error {
	return errors.Join(db.Read.Close(), db.Write.Close())
}

// Open opens the SQLite database at dsn (a file path or file: URI) with the
// pragmas sss relies on, creating the parent directory of a plain file path.
// time.Time arguments are stored as unix seconds.
func Open(dsn string) (*DB, error) {
	if !strings.HasPrefix(dsn, "file:") {
		if err := os.MkdirAll(filepath.Dir(dsn), 0o700); err != nil {
			return nil, fmt.Errorf("database: unable to create directory: %w", err)
		}
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	// temp_store(MEMORY): the scratch Docker image has no /tmp, so file-backed
	// temp files (statement journals, sorts) fail with SQLITE_IOERR_GETTEMPPATH.
	dsn += sep + "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)" +
		"&_pragma=synchronous(NORMAL)&_pragma=temp_store(MEMORY)&_txlock=immediate&_time_integer_format=unix"

	// The writer connects first: it creates the file and switches it to WAL.
	write, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("database: unable to open: %w", err)
	}
	write.SetMaxOpenConns(1)
	read, err := sql.Open("sqlite", dsn+"&_pragma=query_only(1)")
	if err != nil {
		write.Close()
		return nil, fmt.Errorf("database: unable to open: %w", err)
	}
	db := &DB{Read: read, Write: write}
	if err := errors.Join(write.Ping(), read.Ping()); err != nil {
		db.Close()
		return nil, fmt.Errorf("database: unable to connect: %w", err)
	}
	return db, nil
}

// Migrate applies pending migrations, each in its own transaction.
func Migrate(db *DB) error {
	current, err := version(db)
	if err != nil {
		return err
	}

	slog.Info("Running database migrations",
		slog.Int("current_version", current),
		slog.Int("latest_version", len(migrations)),
	)

	for v := current; v < len(migrations); v++ {
		tx, err := db.Write.Begin()
		if err != nil {
			return fmt.Errorf("database: migration v%d: %w", v+1, err)
		}
		if _, err := tx.Exec(migrations[v]); err != nil {
			tx.Rollback()
			return fmt.Errorf("database: migration v%d: %w", v+1, err)
		}
		// PRAGMA does not accept bound parameters.
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", v+1)); err != nil {
			tx.Rollback()
			return fmt.Errorf("database: migration v%d: %w", v+1, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("database: migration v%d: %w", v+1, err)
		}
	}
	return nil
}

// IsSchemaUpToDate reports whether every migration has been applied.
func IsSchemaUpToDate(db *DB) (bool, error) {
	current, err := version(db)
	if err != nil {
		return false, err
	}
	return current >= len(migrations), nil
}

func version(db *DB) (int, error) {
	var v int
	if err := db.Read.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return 0, fmt.Errorf("database: unable to read schema version: %w", err)
	}
	return v, nil
}
