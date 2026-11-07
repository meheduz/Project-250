// Command worker runs timetable generation jobs queued by the API.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"campusflow/services/scheduler/worker"
	"github.com/jackc/pgx/v5/pgxpool"
)

func duration(name string, fallback time.Duration) time.Duration {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback
	}
	value, err := time.ParseDuration(raw)
	if err != nil || value <= 0 {
		log.Fatalf("%s must be a positive duration like 2m, got %q", name, raw)
	}
	return value
}

// setting reads NAME, or the file named by NAME_FILE (as with Docker secrets
// under /run/secrets), without its trailing newline.
func setting(name string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	path := os.Getenv(name + "_FILE")
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatalf("read %s_FILE: %v", name, err)
	}
	return strings.TrimRight(string(data), "\r\n")
}

func main() {
	url := setting("CAMPUSFLOW_DATABASE_URL")
	if url == "" {
		log.Fatal("CAMPUSFLOW_DATABASE_URL is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	poolConfig, err := pgxpool.ParseConfig(url)
	if err != nil {
		log.Fatalf("parse database url: %v", err)
	}
	// Keeps the password out of the URL and the environment.
	if password := setting("CAMPUSFLOW_DATABASE_PASSWORD"); password != "" {
		poolConfig.ConnConfig.Password = password
	}
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		log.Fatalf("create database pool: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("connect to database: %v", err)
	}

	config := worker.Config{
		JobTimeout:   duration("CAMPUSFLOW_WORKER_JOB_TIMEOUT", 2*time.Minute),
		PollInterval: duration("CAMPUSFLOW_WORKER_POLL_INTERVAL", 2*time.Second),
	}
	log.Printf("scheduler worker started (job timeout %s)", config.JobTimeout)
	if err := worker.New(pool, config).Run(ctx); err != nil {
		log.Fatal(err)
	}
	log.Print("scheduler worker stopped")
}
