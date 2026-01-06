package configuration

import (
	"os"
)

type Config struct {
	Port      string
	OutputDir string
	Workers   string
	Prefixes  string
	Env       string

	CronSchedule       string
	RunInitialDownload bool
}

func Load() (*Config, error) {
	return &Config{
		Port:      getEnv("PORT", "8080"),
		OutputDir: getEnv("OUTPUT_DIR", "./tmp"),
		Workers:   getEnv("WORKERS", "10"),
		Prefixes:  getEnv("PREFIXES", "20"),
		Env:       getEnv("APP_ENV", "development"),
		//CronSchedule: "* * * * *",
		CronSchedule:       "",
		RunInitialDownload: true,
	}, nil
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
