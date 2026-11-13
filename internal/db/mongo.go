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
	"ashokshau/tgmusic/internal/config"
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Database encapsulates the MongoDB connection, database, collections, and caches.
type Database struct {
	client      *mongo.Client
	DB          *mongo.Database
	chatDB      *mongo.Collection
	userDB      *mongo.Collection
	playlistDB  *mongo.Collection
	assistantDB *mongo.Collection
	authDB      *mongo.Collection
	langDB      *mongo.Collection
	cacheDB     *mongo.Collection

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

// InitDatabase initializes the database connection and sets up the global instance.
func InitDatabase() error {
	uri := strings.TrimSpace(config.MongoUri)
	if uri == "" {
		return fmt.Errorf("MONGO_URI is empty; add the MongoDB Atlas connection string to Railway Variables")
	}
	if strings.Contains(uri, "<db_password>") || strings.Contains(uri, "<username>") {
		return fmt.Errorf("MONGO_URI still contains a placeholder; replace it with the actual database username and password")
	}

	opts := options.Client().ApplyURI(uri).
		SetMinPoolSize(0).
		SetMaxPoolSize(20).
		SetMaxConnecting(5).
		SetMaxConnIdleTime(10 * time.Minute).
		SetConnectTimeout(15 * time.Second).
		SetServerSelectionTimeout(20 * time.Second)

	client, err := mongo.Connect(opts)
	if err != nil {
		return fmt.Errorf("MongoDB URI/configuration error: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	db := client.Database(config.DbName)
	Instance = &Database{
		client:      client,
		DB:          db,
		chatDB:      db.Collection("chats"),
		userDB:      db.Collection("users"),
		playlistDB:  db.Collection("playlists"),
		assistantDB: db.Collection("assistant"),
		authDB:      db.Collection("auth"),
		langDB:      db.Collection("lang"),
		cacheDB:     db.Collection("cache"),

		chatCache:      cache.NewCache[*Chats](20 * time.Minute),
		userCache:      cache.NewCache[*Users](20 * time.Minute),
		assistantCache: cache.NewCache[int](20 * time.Minute),
		authCache:      cache.NewCache[[]int64](20 * time.Minute),
		langCache:      cache.NewCache[string](20 * time.Minute),
		loggerCache:    cache.NewCache[bool](20 * time.Minute),
		blChatsCache:   cache.NewCache[[]int64](20 * time.Minute),
		blUsersCache:   cache.NewCache[[]int64](20 * time.Minute),
	}

	if err := client.Ping(ctx, nil); err != nil {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = client.Disconnect(closeCtx)
		closeCancel()
		Instance = nil
		return fmt.Errorf("MongoDB connection failed: %w. Check that MONGO_URI has the exact Atlas cluster hostname, the database password is URL-encoded, and Atlas Network Access allows the Railway service", err)
	}

	slog.Info("[DB] The database connection has been successfully established.")
	return nil
}

func toKey(id int64) string {
	return strconv.FormatInt(id, 10)
}

// Close gracefully closes the database connection.
func (db *Database) Close() error {
	ctx, cancel := db.ctx()
	defer cancel()

	slog.Info("[DB] Closing the database connection...")
	return db.client.Disconnect(ctx)
}

func (db *Database) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}
