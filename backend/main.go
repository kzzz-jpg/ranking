package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cmsrank/config"
	"cmsrank/internal/auth"
	"cmsrank/internal/crypto"
	"cmsrank/internal/handler"
	"cmsrank/internal/scoreboard"
	"cmsrank/internal/store"
	"cmsrank/internal/worker"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	rootCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	db, err := store.Open(rootCtx, cfg.DBURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer db.Close()

	if err := os.MkdirAll(cfg.DataScoreboardsDir(), 0o755); err != nil {
		log.Fatalf("data dir: %v", err)
	}

	if err := auth.EnsureBootstrapAdmin(rootCtx, db, cfg.AdminUser, cfg.AdminPass); err != nil {
		log.Fatalf("bootstrap admin: %v", err)
	}

	box, err := crypto.New(cfg.SecretKey)
	if err != nil {
		log.Fatalf("crypto: %v", err)
	}
	authn := auth.New(db, cfg.JWTSecret)
	sbSvc := scoreboard.New(db, cfg.DataDir)
	w := worker.New(db, box, sbSvc, cfg.DataDir, cfg.DumpInsecureTLS, cfg.DumpAllowPrivate)

	srv := handler.New(cfg, db, authn, box, sbSvc, w)
	engine := srv.Build()

	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           engine,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("listening on %s (dev=%v)", cfg.Addr, cfg.Dev)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	// Graceful shutdown.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	log.Println("shutting down")
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutCancel()
	_ = httpSrv.Shutdown(shutCtx)
}
