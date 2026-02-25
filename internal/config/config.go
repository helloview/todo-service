package config

import (
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Port             string
	DatabaseURL      string
	Issuer           string
	Audience         string
	JWTSigningSecret string
	AccessTokenTTL   time.Duration
	RefreshTokenTTL  time.Duration
	SMTPHost         string
	SMTPPort         string
	SMTPUser         string
	SMTPPass         string
	SMTPFrom         string
}

func Load() Config {
	_ = godotenv.Load()

	return Config{
		Port:             getEnv("PORT", "8080"),
		DatabaseURL:      getEnv("DATABASE_URL", ""),
		Issuer:           getEnv("JWT_ISSUER", "https://auth.studio.internal"),
		Audience:         getEnv("JWT_AUDIENCE", "api"),
		JWTSigningSecret: getEnv("JWT_SIGNING_SECRET", ""),
		AccessTokenTTL:   getDurationEnv("ACCESS_TOKEN_TTL_MINUTES", 15),
		RefreshTokenTTL:  getDurationEnv("REFRESH_TOKEN_TTL_HOURS", 24*7),
		SMTPHost:         getEnv("SMTP_HOST", ""),
		SMTPPort:         getEnv("SMTP_PORT", "587"),
		SMTPUser:         getEnv("SMTP_USER", ""),
		SMTPPass:         getEnv("SMTP_PASS", ""),
		SMTPFrom:         getEnv("SMTP_FROM", ""),
	}
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getDurationEnv(key string, fallback int) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return time.Duration(fallback) * time.Minute
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return time.Duration(fallback) * time.Minute
	}
	if key == "REFRESH_TOKEN_TTL_HOURS" {
		return time.Duration(parsed) * time.Hour
	}
	return time.Duration(parsed) * time.Minute
}
