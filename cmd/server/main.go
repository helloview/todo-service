package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"todo-service/internal/auth"
	"todo-service/internal/config"
	todoHTTP "todo-service/internal/todo/http"
	"todo-service/internal/todo/service"
	"todo-service/internal/todo/store"
)

func main() {
	cfg := config.Load()
	logger := newLogger()

	if cfg.DatabaseURL == "" {
		logger.Fatal().Msg("DATABASE_URL is required")
	}
	if strings.TrimSpace(cfg.JWTSigningSecret) == "" {
		logger.Fatal().Msg("JWT_SIGNING_SECRET is required")
	}

	pgStore, err := store.NewPostgresStore(context.Background(), cfg.DatabaseURL)
	if err != nil {
		logger.Fatal().Err(err).Msg("failed to initialize postgres store")
	}
	defer pgStore.Close()

	tokens, err := auth.NewTokenManagerWithSigningSecret(
		cfg.Issuer,
		cfg.Audience,
		cfg.AccessTokenTTL,
		cfg.RefreshTokenTTL,
		cfg.JWTSigningSecret,
	)
	if err != nil {
		logger.Fatal().Err(err).Msg("failed to initialize token manager")
	}

	todoService := service.NewService(pgStore)
	handler := todoHTTP.NewRouter(todoService, tokens, logger)

	port := strings.TrimSpace(os.Getenv("TODO_PORT"))
	if port == "" {
		port = "8081"
	}
	address := fmt.Sprintf(":%s", port)

	server := &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	logger.Info().Str("addr", address).Msg("todo service started")
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Fatal().Err(err).Msg("server crashed")
	}
}

func newLogger() zerolog.Logger {
	writer := zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: time.RFC3339, NoColor: false}
	return zerolog.New(writer).With().Timestamp().Logger()
}
