package database

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Database struct {
	DB *sql.DB
}

// New opens SQLite with connection-level pragmas and applies idempotent migrations.
func New() (*Database, error) {
	dbPath := strings.TrimSpace(os.Getenv("DB_PATH"))
	if dbPath == "" {
		dbPath = "chat.db"
	}

	separator := "?"
	if strings.Contains(dbPath, "?") {
		separator = "&"
	}
	dsn := dbPath + separator + "_busy_timeout=5000&_journal_mode=WAL&_foreign_keys=on&_synchronous=NORMAL"

	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)
	db.SetConnMaxIdleTime(5 * time.Minute)
	db.SetConnMaxLifetime(0)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	if _, err := db.ExecContext(ctx, "PRAGMA journal_mode=WAL"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("enable SQLite WAL mode: %w", err)
	}

	d := &Database{DB: db}
	if err := d.createTables(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("initialize database schema: %w", err)
	}
	return d, nil
}

func (d *Database) createTables(ctx context.Context) error {
	const schema = `
CREATE TABLE IF NOT EXISTS users (
	id TEXT PRIMARY KEY,
	username TEXT UNIQUE,
	password TEXT,
	pubkey TEXT,
	bio TEXT DEFAULT '',
	location TEXT DEFAULT '',
	latitude REAL DEFAULT 0,
	longitude REAL DEFAULT 0,
	birthday TEXT DEFAULT '',
	profile_color TEXT DEFAULT '',
	avatar_url TEXT DEFAULT ''
);

CREATE TABLE IF NOT EXISTS messages (
	id TEXT PRIMARY KEY,
	chat_id TEXT,
	sender TEXT,
	receiver TEXT,
	group_id TEXT DEFAULT '',
	data TEXT,
	iv TEXT DEFAULT '',
	key_sender TEXT DEFAULT '',
	key_receiver TEXT DEFAULT '',
	created_at INTEGER,
	status TEXT DEFAULT 'sent',
	reply_to TEXT DEFAULT '',
	forwarded_from TEXT NOT NULL DEFAULT '',
	forwarded_from_group TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS groups (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	creator_id TEXT NOT NULL,
	created_at INTEGER,
	FOREIGN KEY (creator_id) REFERENCES users(id)
);

CREATE TABLE IF NOT EXISTS group_members (
	group_id TEXT NOT NULL,
	user_id TEXT NOT NULL,
	joined_at INTEGER,
	last_seen_at INTEGER DEFAULT 0,
	role TEXT DEFAULT 'member',
	PRIMARY KEY (group_id, user_id),
	FOREIGN KEY (group_id) REFERENCES groups(id) ON DELETE CASCADE,
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS user_chat_preferences (
	user_id TEXT NOT NULL,
	chat_id TEXT NOT NULL,
	wallpaper TEXT NOT NULL DEFAULT '',
	updated_at INTEGER NOT NULL,
	PRIMARY KEY (user_id, chat_id),
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);
`
	if _, err := d.DB.ExecContext(ctx, schema); err != nil {
		return err
	}

	// Repeatable migrations preserve databases created by previous releases.
	migrations := []struct{ table, column, definition string }{
		{"group_members", "last_seen_at", "INTEGER DEFAULT 0"},
		{"messages", "forwarded_from", "TEXT NOT NULL DEFAULT ''"},
		{"messages", "forwarded_from_group", "TEXT NOT NULL DEFAULT ''"},
		{"users", "avatar_url", "TEXT DEFAULT ''"},
	}
	for _, migration := range migrations {
		if err := ensureColumn(ctx, d.DB, migration.table, migration.column, migration.definition); err != nil {
			return err
		}
	}

	indexes := []string{
		"CREATE INDEX IF NOT EXISTS idx_messages_group ON messages(group_id)",
		"CREATE INDEX IF NOT EXISTS idx_messages_chat ON messages(chat_id)",
		"CREATE INDEX IF NOT EXISTS idx_messages_group_created ON messages(group_id, created_at DESC)",
		"CREATE INDEX IF NOT EXISTS idx_messages_chat_created ON messages(chat_id, created_at DESC)",
		"CREATE INDEX IF NOT EXISTS idx_messages_receiver_status ON messages(receiver, status)",
		"CREATE INDEX IF NOT EXISTS idx_group_members_user ON group_members(user_id)",
	}
	for _, query := range indexes {
		if _, err := d.DB.ExecContext(ctx, query); err != nil {
			return err
		}
	}
	return nil
}

func ensureColumn(ctx context.Context, db *sql.DB, table, column, definition string) error {
	rows, err := db.QueryContext(ctx, "PRAGMA table_info("+table+")")
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, dataType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &primaryKey); err != nil {
			_ = rows.Close()
			return err
		}
		if name == column {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if found {
		return nil
	}
	_, err = db.ExecContext(ctx, "ALTER TABLE "+table+" ADD COLUMN "+column+" "+definition)
	return err
}

func (d *Database) Close() error {
	if d == nil || d.DB == nil {
		return nil
	}
	return d.DB.Close()
}
