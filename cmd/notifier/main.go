package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/wtfbrubs/oci-announcements-notifier/internal/config"
	"github.com/wtfbrubs/oci-announcements-notifier/internal/notifier"
	"github.com/wtfbrubs/oci-announcements-notifier/internal/state"
)

func main() {
	configPath := flag.String("config", "config.yaml", "path to config file")
	flag.Parse()

	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Error("load config", "err", err)
		os.Exit(1)
	}

	st, err := state.New(cfg.StateDir)
	if err != nil {
		log.Error("init state store", "err", err)
		os.Exit(1)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	r := notifier.New(cfg, st, log)
	if err := r.Run(ctx); err != nil {
		log.Error("run", "err", err)
		os.Exit(1)
	}
	log.Info("done", "tenancies", len(cfg.Tenancies))
}
