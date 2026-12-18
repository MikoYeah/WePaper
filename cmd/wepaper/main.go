package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/MikoYeah/WePaper/internal/api"
	"github.com/MikoYeah/WePaper/internal/auth"
	"github.com/MikoYeah/WePaper/internal/config"
	"github.com/MikoYeah/WePaper/internal/store"
	"github.com/MikoYeah/WePaper/internal/typst"
	"github.com/MikoYeah/WePaper/web"
)

func main() {
	cfg := config.Load()

	st, err := store.NewSQLite(cfg.DBDSN)
	if err != nil {
		log.Fatalf("init store failed: %v", err)
	}
	defer st.Close()

	authMgr := auth.NewManager(cfg.Secret, cfg.AdminPassword, cfg.TrustProxy)
	compiler := typst.NewCompiler(cfg.TypstBin, cfg.FontDir)
	srv := api.NewServer(st, authMgr, compiler, web.FS)

	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	// Daily automated SQLite hot-backup goroutine (retains last 7 snapshots in ./data/backups/)
	go func() {
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			_ = os.MkdirAll("./data/backups", 0o755)
			dst := "./data/backups/wepaper_" + time.Now().Format("20060102_150405") + ".db"
			if err := st.BackupToFile(context.Background(), dst); err != nil {
				log.Printf("auto backup failed: %v", err)
			} else {
				log.Printf("auto backup created: %s", dst)
			}
		}
	}()

	go func() {
		log.Printf("WePaper listening on %s (db=%s, typst=%v)", cfg.Addr, cfg.DBDSN, compiler.Available())
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
	log.Println("WePaper stopped cleanly")
}
