package database

import (
	"bytes"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"sss/internal/crypto"
)

func TestMigrateIsIdempotent(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if ok, err := IsSchemaUpToDate(db); err != nil || ok {
		t.Fatalf("fresh database: got up to date=%v err=%v", ok, err)
	}
	for range 2 {
		if err := Migrate(db); err != nil {
			t.Fatal(err)
		}
	}
	if ok, err := IsSchemaUpToDate(db); err != nil || !ok {
		t.Fatalf("migrated database: got up to date=%v err=%v", ok, err)
	}

	var journalMode string
	var foreignKeys int
	db.Read.QueryRow(`PRAGMA journal_mode`).Scan(&journalMode)
	db.Read.QueryRow(`PRAGMA foreign_keys`).Scan(&foreignKeys)
	if journalMode != "wal" || foreignKeys != 1 {
		t.Fatalf("pragmas: journal_mode=%q foreign_keys=%d", journalMode, foreignKeys)
	}

	var lowered string
	if err := db.Read.QueryRow(`SELECT lower('ÉCOLE')`).Scan(&lowered); err != nil || lowered != "école" {
		t.Fatalf("lower: got %q err=%v", lowered, err)
	}
}

// hashSecretsMigration is the index of the migration that replaced the stored
// API key and Fever token with SHA-256 digests.
const hashSecretsMigration = 3

func TestHashSecretsMigrationKeepsExistingKeys(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	// Build the schema of the release before the migration, with plaintext secrets.
	for v, m := range migrations[:hashSecretsMigration] {
		if _, err := db.Write.Exec(m); err != nil {
			t.Fatalf("migration v%d: %v", v+1, err)
		}
	}
	if _, err := db.Write.Exec(fmt.Sprintf("PRAGMA user_version = %d", hashSecretsMigration)); err != nil {
		t.Fatal(err)
	}
	const apiToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	const feverToken = "21A39285884A268D6458E3FDEB08BEAC"
	for _, stmt := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO users (id, username) VALUES (1, 'alice'), (2, 'bob')`, nil},
		{`INSERT INTO api_keys (user_id, token, description, last_used_at, created_at) VALUES (1, $1, 'client', 1700000000, 1600000000)`, []any{apiToken}},
		{`INSERT INTO api_keys (user_id, token, description) VALUES (1, 'other-token', 'other')`, nil},
		{`INSERT INTO integrations (user_id, fever_enabled, fever_username, fever_token) VALUES (1, 1, 'alice', $1)`, []any{feverToken}},
		{`INSERT INTO integrations (user_id) VALUES (2)`, nil},
	} {
		if _, err := db.Write.Exec(stmt.query, stmt.args...); err != nil {
			t.Fatal(err)
		}
	}

	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}

	var (
		hash        []byte
		description string
		lastUsedAt  sql.NullInt64
		createdAt   int64
	)
	err = db.Read.QueryRow(`SELECT token_hash, description, last_used_at, created_at FROM api_keys WHERE user_id=1 AND description='client'`).
		Scan(&hash, &description, &lastUsedAt, &createdAt)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(hash, crypto.HashToken(apiToken)) || lastUsedAt.Int64 != 1700000000 || createdAt != 1600000000 {
		t.Errorf("api key: hash match=%v last_used_at=%v created_at=%d", bytes.Equal(hash, crypto.HashToken(apiToken)), lastUsedAt, createdAt)
	}
	var count int
	if err := db.Read.QueryRow(`SELECT count(*) FROM api_keys`).Scan(&count); err != nil || count != 2 {
		t.Errorf("api_keys rows: got %d err=%v", count, err)
	}
	var columns int
	if err := db.Read.QueryRow(`SELECT count(*) FROM pragma_table_info('api_keys') WHERE name='token'`).Scan(&columns); err != nil || columns != 0 {
		t.Errorf("api_keys.token must be dropped: got %d err=%v", columns, err)
	}
	if _, err := db.Write.Exec(`INSERT INTO api_keys (user_id, token_hash, description) VALUES (2, $1, 'dup')`, crypto.HashToken(apiToken)); err == nil {
		t.Error("api_keys.token_hash must stay unique")
	}

	// The Fever token is hashed after lowercasing it; users without one get NULL.
	if err := db.Read.QueryRow(`SELECT fever_token_hash FROM integrations WHERE user_id=1`).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(hash, crypto.HashToken("21a39285884a268d6458e3fdeb08beac")) {
		t.Errorf("fever_token_hash does not match the digest of the lowercase token")
	}
	var noToken []byte
	if err := db.Read.QueryRow(`SELECT fever_token_hash FROM integrations WHERE user_id=2`).Scan(&noToken); err != nil || noToken != nil {
		t.Errorf("empty Fever token: got %x err=%v", noToken, err)
	}
	if err := db.Read.QueryRow(`SELECT count(*) FROM pragma_table_info('integrations') WHERE name='fever_token'`).Scan(&columns); err != nil || columns != 0 {
		t.Errorf("integrations.fever_token must be dropped: got %d err=%v", columns, err)
	}
}
