package config

import "os"

type Config struct {
	HTTPAddr  string
	DatabaseURL string
}

func FromEnvironment() Config {
	addr := os.Getenv("CAMPUSFLOW_HTTP_ADDR")
	if addr == "" { addr = ":8080" }
	return Config{HTTPAddr: addr, DatabaseURL: os.Getenv("CAMPUSFLOW_DATABASE_URL")}
}
