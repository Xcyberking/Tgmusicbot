/*
 * TgMusicBot - Telegram Music Bot
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/AshokShau/TgMusicBot
 */

package db

import (
	"ashokshau/tgmusic/internal/cache"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// Collections used by the bot. Each document is stored as a JSON object.
const (
	collChats      = "chats"
	collUsers      = "users"
	collPlaylists  = "playlists"
	collAssistant  = "assistant"
	collAuth       = "auth"
	collLang       = "lang"
	collCache      = "cache"
	defaultDBFile  = "botdata.db"
	botSettingsKey = "setting_"
)

// Database encapsulates the SQLite connection and the in-memory caches.
// The storage layer keeps MongoDB-like document semantics so the rest of the
// bot can keep its original API.
type Database struct {
	sqlDB *sql.DB
	mu    sync.Mutex

	chatCache      *cache.Cache[*Chats]
	userCache      *cache.Cache[*Users]
	assistantCache *cache.Cache[int]
	authCache      *cache.Cache[[]int64]
	langCache      *cache.Cache[string]
	loggerCache    *cache.Cache[bool]
	blChatsCache   *cache.Cache[[]int64]
	blUsersCache   *cache.Cache[[]int64]
}

// Instance is the global singleton for the database.
var Instance *Database

// InitDatabase opens (and creates when missing) the embedded database file.
func InitDatabase() error {
	path := strings.TrimSpace(os.Getenv("DB_PATH"))
	if path == "" {
		path = defaultDBFile
	}

	dsn := path + "?_busy_timeout=10000&_journal_mode=WAL&_synchronous=NORMAL&_txlock=immediate"
	conn, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return fmt.Errorf("database open failed: %w", err)
	}
	// A single writer keeps the file consistent and the memory footprint tiny.
	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)
	conn.SetConnMaxLifetime(0)

	if _, err = conn.Exec(`
		CREATE TABLE IF NOT EXISTS docs (
			coll TEXT NOT NULL,
			id   TEXT NOT NULL,
			doc  TEXT NOT NULL,
			PRIMARY KEY (coll, id)
		);`); err != nil {
		_ = conn.Close()
		return fmt.Errorf("database init failed: %w", err)
	}

	Instance = &Database{
		sqlDB: conn,

		chatCache:      cache.NewCache[*Chats](20 * time.Minute),
		userCache:      cache.NewCache[*Users](20 * time.Minute),
		assistantCache: cache.NewCache[int](20 * time.Minute),
		authCache:      cache.NewCache[[]int64](20 * time.Minute),
		langCache:      cache.NewCache[string](20 * time.Minute),
		loggerCache:    cache.NewCache[bool](20 * time.Minute),
		blChatsCache:   cache.NewCache[[]int64](20 * time.Minute),
		blUsersCache:   cache.NewCache[[]int64](20 * time.Minute),
	}

	slog.Info("[DB] Embedded database is ready.", "path", path)
	return nil
}

func toKey(id int64) string {
	return strconv.FormatInt(id, 10)
}

// Close flushes and closes the database.
func (db *Database) Close() error {
	if db == nil || db.sqlDB == nil {
		return nil
	}
	slog.Info("[DB] Closing the database connection...")
	if _, err := db.sqlDB.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		slog.Warn("[DB] checkpoint failed", "error", err)
	}
	return db.sqlDB.Close()
}

func (db *Database) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

// loadDoc reads a document, returning nil when it does not exist.
func (db *Database) loadDoc(coll, id string) (map[string]any, error) {
	if db.sqlDB == nil {
		return nil, fmt.Errorf("database is not initialised")
	}
	var raw string
	err := db.sqlDB.QueryRow("SELECT doc FROM docs WHERE coll = ? AND id = ?", coll, id).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var doc map[string]any
	if err = dec.Decode(&doc); err != nil {
		return nil, err
	}
	return doc, nil
}

func (db *Database) saveDoc(coll, id string, doc map[string]any) error {
	if _, ok := doc["_id"]; !ok {
		if asInt, convErr := strconv.ParseInt(id, 10, 64); convErr == nil {
			doc["_id"] = asInt
		} else {
			doc["_id"] = id
		}
	}
	blob, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	_, err = db.sqlDB.Exec(
		"INSERT INTO docs (coll, id, doc) VALUES (?, ?, ?) ON CONFLICT(coll, id) DO UPDATE SET doc = excluded.doc",
		coll, id, string(blob),
	)
	return err
}

// setFields merges the given fields into a document, creating it when missing.
func (db *Database) setFields(coll, id string, fields map[string]any) error {
	db.mu.Lock()
	defer db.mu.Unlock()

	doc, err := db.loadDoc(coll, id)
	if err != nil {
		return err
	}
	if doc == nil {
		doc = map[string]any{}
	}
	for k, v := range fields {
		doc[k] = v
	}
	return db.saveDoc(coll, id, doc)
}

// unsetFields removes the given fields from a document.
func (db *Database) unsetFields(coll, id string, keys ...string) error {
	db.mu.Lock()
	defer db.mu.Unlock()

	doc, err := db.loadDoc(coll, id)
	if err != nil || doc == nil {
		return err
	}
	for _, k := range keys {
		delete(doc, k)
	}
	return db.saveDoc(coll, id, doc)
}

func (db *Database) deleteDoc(coll, id string) (int64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()

	res, err := db.sqlDB.Exec("DELETE FROM docs WHERE coll = ? AND id = ?", coll, id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (db *Database) deleteCollection(coll string) (int64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()

	res, err := db.sqlDB.Exec("DELETE FROM docs WHERE coll = ?", coll)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (db *Database) listDocs(coll string) ([]map[string]any, error) {
	if db.sqlDB == nil {
		return nil, fmt.Errorf("database is not initialised")
	}
	rows, err := db.sqlDB.Query("SELECT doc FROM docs WHERE coll = ?", coll)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []map[string]any
	for rows.Next() {
		var raw string
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.UseNumber()
		var doc map[string]any
		if err = dec.Decode(&doc); err != nil {
			return nil, err
		}
		out = append(out, doc)
	}
	return out, rows.Err()
}

func (db *Database) listDocsWith(coll, field string, value any) ([]map[string]any, error) {
	all, err := db.listDocs(coll)
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for _, doc := range all {
		if valuesEqual(doc[field], value) {
			out = append(out, doc)
		}
	}
	return out, nil
}

// addToSet appends value to an array field unless it is already present.
func (db *Database) addToSet(coll, id, field string, value any) error {
	db.mu.Lock()
	defer db.mu.Unlock()

	doc, err := db.loadDoc(coll, id)
	if err != nil {
		return err
	}
	if doc == nil {
		doc = map[string]any{}
	}
	list := toSlice(doc[field])
	for _, item := range list {
		if valuesEqual(item, value) {
			return nil
		}
	}
	doc[field] = append(list, value)
	return db.saveDoc(coll, id, doc)
}

// pullArrayValue removes every matching entry from an array field.
func (db *Database) pullArrayValue(coll, id, field string, value any) error {
	db.mu.Lock()
	defer db.mu.Unlock()

	doc, err := db.loadDoc(coll, id)
	if err != nil || doc == nil {
		return err
	}
	list := toSlice(doc[field])
	kept := make([]any, 0, len(list))
	for _, item := range list {
		if !valuesEqual(item, value) {
			kept = append(kept, item)
		}
	}
	doc[field] = kept
	return db.saveDoc(coll, id, doc)
}

// pullObjectField removes array entries whose field matches value.
func (db *Database) pullObjectField(coll, id, field, key string, value any) error {
	db.mu.Lock()
	defer db.mu.Unlock()

	doc, err := db.loadDoc(coll, id)
	if err != nil || doc == nil {
		return err
	}
	list := toSlice(doc[field])
	kept := make([]any, 0, len(list))
	for _, item := range list {
		if obj, ok := item.(map[string]any); ok && valuesEqual(obj[key], value) {
			continue
		}
		kept = append(kept, item)
	}
	doc[field] = kept
	return db.saveDoc(coll, id, doc)
}

// decodeDoc converts a stored document into a typed struct.
func decodeDoc(doc map[string]any, out any) error {
	blob, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	return json.Unmarshal(blob, out)
}

func toSlice(v any) []any {
	switch value := v.(type) {
	case nil:
		return nil
	case []any:
		return append([]any{}, value...)
	default:
		rv := reflect.ValueOf(v)
		if rv.Kind() == reflect.Slice {
			out := make([]any, 0, rv.Len())
			for i := range rv.Len() {
				out = append(out, rv.Index(i).Interface())
			}
			return out
		}
		return []any{v}
	}
}

func valuesEqual(a, b any) bool {
	return normalizeNumber(a) == normalizeNumber(b)
}

func normalizeNumber(v any) string {
	switch value := v.(type) {
	case nil:
		return ""
	case json.Number:
		if i, err := value.Int64(); err == nil {
			return strconv.FormatInt(i, 10)
		}
		return value.String()
	case int:
		return strconv.FormatInt(int64(value), 10)
	case int32:
		return strconv.FormatInt(int64(value), 10)
	case int64:
		return strconv.FormatInt(value, 10)
	case float64:
		if value == float64(int64(value)) {
			return strconv.FormatInt(int64(value), 10)
		}
		return strconv.FormatFloat(value, 'f', -1, 64)
	case string:
		return value
	case bool:
		if value {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprint(value)
	}
}

func toInt64(v any) int64 {
	switch value := v.(type) {
	case json.Number:
		i, _ := value.Int64()
		return i
	case int64:
		return value
	case int:
		return int64(value)
	case float64:
		return int64(value)
	case string:
		i, _ := strconv.ParseInt(value, 10, 64)
		return i
	}
	return 0
}

func toInt(v any) int {
	switch value := v.(type) {
	case json.Number:
		i, _ := value.Int64()
		return int(i)
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	}
	return 0
}

func toBool(v any) bool {
	switch value := v.(type) {
	case bool:
		return value
	case json.Number:
		i, _ := value.Int64()
		return i != 0
	case string:
		return value == "true" || value == "1"
	}
	return false
}

func toInt64Slice(v any) []int64 {
	list := toSlice(v)
	out := make([]int64, 0, len(list))
	for _, item := range list {
		out = append(out, toInt64(item))
	}
	return out
}
