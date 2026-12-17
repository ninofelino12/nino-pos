package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/joho/godotenv"

	"felino-pos/internal/app"
)

func main() {
	_ = godotenv.Load()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}
	if os.Getenv("VERCEL") != "" || os.Getenv("VERCEL_ENV") != "" {
		dataDir = "/tmp"
	}
	dbPath := filepath.Join(dataDir, "felino.db")

	_ = os.MkdirAll(dataDir, 0o755)

	db, err := app.OpenDB(dbPath)
	if err != nil {
		log.Fatalf("Gagal membuka database: %v", err)
	}
	defer db.Close()
	if err := app.Seed(db); err != nil {
		log.Fatalf("Gagal mengisi data awal: %v", err)
	}

	a, err := app.New(db, dataDir)
	if err != nil {
		log.Fatalf("Gagal inisialisasi aplikasi: %v", err)
	}

	func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		msg, err := a.ImportFromNeon(ctx, false)
		if err != nil {
			log.Printf("Import Neon dilewati: %v", err)
		} else if msg != "" {
			log.Printf("%s", msg)
		}
	}()
	app.SeedFallbackProducts(db)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           a.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("FELINO POS berjalan di http://localhost:%s", port)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server berhenti: %v", err)
	}
}
