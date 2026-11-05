// Command worker runs timetable generation jobs queued by the API.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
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

func main() {
	url := os.Getenv("CAMPUSFLOW_DATABASE_URL")
	if url == "" {
		log.Fatal("CAMPUSFLOW_DATABASE_URL is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		log.Fatalf("parse database url: %v", err)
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
