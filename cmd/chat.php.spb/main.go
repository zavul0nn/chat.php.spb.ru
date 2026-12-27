package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"chat.php.spb/internal/chat"
	"chat.php.spb/internal/config"
	httpserver "chat.php.spb/internal/server"
	"chat.php.spb/internal/settings"
	"chat.php.spb/internal/stats"
	"chat.php.spb/internal/store"
)

func main() {
	var configPath string
	flag.StringVar(&configPath, "config", "config.toml", "path to TOML configuration file")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load(configPath)
	if err != nil {
		logger.Error("load config", "err", err)
		os.Exit(1)
	}
	st, err := store.Open(cfg.Database)
	if err != nil {
		logger.Error("open database", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	set, err := settings.NewManager(ctx, st)
	if err != nil {
		logger.Error("load settings", "err", err)
		os.Exit(1)
	}
	statsMgr := stats.New(st, set, logger)
	go statsMgr.Start(ctx)
	hub := chat.NewHub(st, set, logger)
	hub.SetStats(statsMgr)
	go hub.RunMaintenance(ctx)

	app, err := httpserver.New(cfg, st, set, hub, logger)
	if err != nil {
		logger.Error("init server", "err", err)
		os.Exit(1)
	}
	app.SetStats(statsMgr)
	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errc := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", cfg.Listen, "public_url", cfg.PublicURL, "version", chat.ServerVersion)
		errc <- srv.ListenAndServe()
	}()

	select {
	case sig := <-ctx.Done():
		_ = sig
		logger.Info("shutting down")
	case err := <-errc:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server", "err", err)
			os.Exit(1)
		}
	}

	hub.Shutdown("Сервер перезапускается, подождите немного...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Warn("graceful shutdown timeout, closing", "err", err)
		_ = srv.Close()
	}
	flushCtx, flushCancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := statsMgr.Flush(flushCtx); err != nil {
		logger.Warn("flush stats", "err", err)
	}
	flushCancel()
}
