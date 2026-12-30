package main

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"allstack/internal/content"
	"allstack/internal/database"
	"allstack/internal/desktopupdate"
	"allstack/internal/replay"
)

//go:embed migrations/*.sql
var migrations embed.FS

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	addr := env("APP_ADDR", "127.0.0.1:8080")
	databasePath := env("APP_DB", "data/server.db")
	if err := os.MkdirAll(filepath.Dir(databasePath), 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(databasePath, os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	db, err := database.Open(ctx, databasePath)
	if err != nil {
		return err
	}
	defer db.Close()
	app, err := newApp(ctx, db)
	if err != nil {
		return err
	}
	app.releaseDir = env("APP_RELEASE_DIR", filepath.Join(filepath.Dir(databasePath), "releases"))
	if err := app.bootstrap(ctx, os.Getenv("APP_ADMIN_USERNAME"), os.Getenv("APP_ADMIN_PASSWORD")); err != nil {
		return err
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	log.Printf("一行 API 正在监听 %s", listener.Addr())
	server := &http.Server{
		Handler: app.routes(), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second,
		IdleTimeout: 45 * time.Second, MaxHeaderBytes: 16 << 10,
	}
	cleanupDone := make(chan struct{})
	go func() { defer close(cleanupDone); app.expireFeedback(ctx) }()
	defer func() { stop(); <-cleanupDone }()
	workerDone := make(chan struct{})
	go func() { defer close(workerDone); app.replayWorker(ctx) }()
	defer func() { stop(); <-workerDone }()
	shutdown := make(chan struct{})
	go func() {
		defer close(shutdown)
		<-ctx.Done()
		timeout, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_ = server.Shutdown(timeout)
	}()
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-shutdown
	return nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS platform_migrations(version TEXT PRIMARY KEY)"); err != nil {
		return err
	}
	files, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	for _, file := range files {
		var applied bool
		err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM platform_migrations WHERE version=?)", file.Name()).Scan(&applied)
		if err != nil {
			return err
		}
		if applied {
			continue
		}
		statement, err := migrations.ReadFile("migrations/" + file.Name())
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(statement)); err != nil {
			return fmt.Errorf("migration %s: %w", file.Name(), err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO platform_migrations VALUES(?)", file.Name()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func newApp(ctx context.Context, db *sql.DB) (*app, error) {
	ratingReviewers, err := strconv.Atoi(env("APP_RATING_REVIEWERS", "3"))
	if err != nil || ratingReviewers < 3 || ratingReviewers > 9 || ratingReviewers%2 == 0 {
		return nil, errors.New("APP_RATING_REVIEWERS 必须为 3 至 9 之间的奇数")
	}
	if err := migrate(ctx, db); err != nil {
		return nil, err
	}
	courses, err := content.NewStore(ctx, db)
	if err != nil {
		return nil, err
	}
	if err := courses.Seed(ctx); err != nil {
		return nil, err
	}
	// Adopt existing pending work and qualifying relationships on upgrade.
	if err := mutation(ctx, db, func(tx *sql.Tx) error { return refreshMentoring(ctx, tx, "") }); err != nil {
		return nil, err
	}
	origins := make(map[string]bool)
	for origin := range strings.SplitSeq(env("APP_ALLOWED_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173,http://localhost:5174,http://127.0.0.1:5174"), ",") {
		origins[strings.TrimSpace(origin)] = true
	}
	return &app{db: db, releaseKey: desktopupdate.PublicKey, releaseDir: env("APP_RELEASE_DIR", "data/releases"), replayer: replay.Local(), ratingReviewers: ratingReviewers, trustProxy: os.Getenv("APP_TRUST_PROXY") == "1", courses: courses, github: newGitHub(os.Getenv("GITHUB_TOKEN"), os.Getenv("GITHUB_CLIENT_ID")), origins: origins, limits: make(map[string]limitWindow)}, nil
}
