package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"backend/internal/config"
	"backend/internal/server"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	serverConfig, err := config.Load()
	if err != nil {
		return err
	}

	connectContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	database, err := pgxpool.New(connectContext, serverConfig.DatabaseURL())
	if err != nil {
		return fmt.Errorf("create database pool: %w", err)
	}
	defer database.Close()
	if err := database.Ping(connectContext); err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	log.Print("connected to PostgreSQL")

	address := fmt.Sprintf(":%d", serverConfig.Port)
	log.Printf("server listening on %s", address)
	httpServer := &http.Server{
		Addr:              address,
		Handler:           server.NewRouter(database, serverConfig.JWTSecret, serverConfig.CORSAllowedOrigin),
		ReadTimeout:       15 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	if err := httpServer.ListenAndServe(); err != nil {
		return fmt.Errorf("HTTP server: %w", err)
	}
	return nil
}
