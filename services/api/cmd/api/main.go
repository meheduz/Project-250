package main

import (
	"context"
	"log"

	"campusflow/services/api/internal/app"
	"campusflow/services/api/internal/config"
)

func main() {
	cfg, err := config.FromEnvironment()
	if err != nil {
		log.Fatal(err)
	}
	router, closeApp, err := app.New(context.Background(), cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer closeApp()
	log.Printf("campusflow api listening on %s", cfg.HTTPAddr)
	if err := router.Run(cfg.HTTPAddr); err != nil {
		log.Fatal(err)
	}
}
