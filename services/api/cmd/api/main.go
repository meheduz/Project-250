package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	// Embeds the time zone database: the distroless image has none.
	_ "time/tzdata"

	"campusflow/services/api/internal/app"
	"campusflow/services/api/internal/config"
	"campusflow/services/api/internal/database"
	"github.com/gin-gonic/gin"
)

// shutdownGrace is how long in-flight requests get to finish on SIGTERM.
const shutdownGrace = 20 * time.Second

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "migrate":
			os.Exit(migrate())
		case "healthcheck":
			os.Exit(healthcheck())
		default:
			log.Fatalf("unknown command %q (expected migrate or healthcheck)", os.Args[1])
		}
	}
	if os.Getenv(gin.EnvGinMode) == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	cfg, err := config.FromEnvironment()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	router, closeApp, err := app.New(ctx, cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer closeApp()

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	errs := make(chan error, 1)
	go func() {
		log.Printf("campusflow api listening on %s", cfg.HTTPAddr)
		errs <- server.ListenAndServe()
	}()

	select {
	case err := <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Printf("server stopped: %v", err)
			closeApp()
			os.Exit(1)
		}
	case <-ctx.Done():
		log.Print("shutting down: finishing in-flight requests")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("graceful shutdown failed: %v", err)
		}
	}
}

// migrate applies pending migrations and exits. Run it as a one-off step
// before starting the API, with a database role that may change the schema.
func migrate() int {
	cfg, err := config.FromEnvironment()
	if err != nil {
		log.Print(err)
		return 1
	}
	if cfg.DatabaseURL == "" {
		log.Print("CAMPUSFLOW_DATABASE_URL is required to migrate")
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Print(err)
		return 1
	}
	defer pool.Close()
	if err := app.Migrate(ctx, pool, cfg.MigrationsDir); err != nil {
		log.Print(err)
		return 1
	}
	log.Print("database schema is up to date")
	return 0
}

// healthcheck asks the local API for /health, for container health checks in
// images without a shell or wget.
func healthcheck() int {
	addr := os.Getenv("CAMPUSFLOW_HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 1
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	httpClient := http.Client{Timeout: 3 * time.Second}
	response, err := httpClient.Get("http://" + net.JoinHostPort(host, port) + "/health")
	if err != nil {
		return 1
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
