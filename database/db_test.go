package database

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func TestNewMigratesLegacySchema(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")
	legacy, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec(`
		CREATE TABLE users (id TEXT PRIMARY KEY, username TEXT UNIQUE, password TEXT);
		CREATE TABLE messages (
			id TEXT PRIMARY KEY, chat_id TEXT, sender TEXT, receiver TEXT,
			group_id TEXT DEFAULT '', data TEXT, iv TEXT DEFAULT '',
			key_sender TEXT DEFAULT '', key_receiver TEXT DEFAULT '',
			created_at INTEGER, status TEXT DEFAULT 'sent', reply_to TEXT DEFAULT ''
		);
		CREATE TABLE groups (
			id TEXT PRIMARY KEY, name TEXT NOT NULL, creator_id TEXT NOT NULL, created_at INTEGER
		);
		CREATE TABLE group_members (
			group_id TEXT NOT NULL, user_id TEXT NOT NULL, joined_at INTEGER,
			role TEXT DEFAULT 'member', PRIMARY KEY (group_id, user_id)
		);
	`)
	if err != nil {
		_ = legacy.Close()
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	t.Setenv("DB_PATH", dbPath)
	db, err := New()
	if err != nil {
		t.Fatalf("New() should upgrade the legacy schema: %v", err)
	}
	defer db.Close()

	assertColumn := func(table, expected string) {
		t.Helper()
		rows, err := db.DB.Query("PRAGMA table_info(" + table + ")")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		found := false
		for rows.Next() {
			var cid, notNull, primaryKey int
			var name, dataType string
			var defaultValue sql.NullString
			if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &primaryKey); err != nil {
				t.Fatal(err)
			}
			if name == expected {
				found = true
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if !found {
			t.Errorf("expected %s.%s to exist after migration", table, expected)
		}
	}

	assertColumn("users", "avatar_url")
	assertColumn("group_members", "last_seen_at")
	assertColumn("messages", "forwarded_from")
	assertColumn("messages", "forwarded_from_group")

	var preferencesTable int
	if err := db.DB.QueryRow(
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'user_chat_preferences'",
	).Scan(&preferencesTable); err != nil {
		t.Fatal(err)
	}
	if preferencesTable != 1 {
		t.Fatal("expected user_chat_preferences table to be created")
	}
}
