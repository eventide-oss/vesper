// Copyright 2026 The Vesper Authors
// SPDX-License-Identifier: Apache-2.0

// The api component of the stack of TestPreviewStack, as in vesper-demo:
// GET /api/name answers the name in the table seeded in the postgres
// component, which it reaches by its name with the password Vesper
// generates for the preview (DATABASE_PASSWORD).
package main

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	dsn := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword("postgres", os.Getenv("DATABASE_PASSWORD")),
		Host:     "postgres:5432",
		Path:     "/postgres",
		RawQuery: "sslmode=disable&connect_timeout=3",
	}
	// The pool connects on first use: the api starts while the database is
	// still starting, since a preview has no start order.
	pool, err := pgxpool.New(context.Background(), dsn.String())
	if err != nil {
		log.Fatalf("database configuration: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/name", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		var name string
		if err := pool.QueryRow(ctx, `SELECT name FROM seeded`).Scan(&name); err != nil {
			log.Printf("database: %v", err)
			http.Error(w, "the database is not reachable yet", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(name + "\n"))
	})

	server := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.ListenAndServe())
}
