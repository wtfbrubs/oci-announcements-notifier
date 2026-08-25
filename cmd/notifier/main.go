package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/wtfbrubs/oci-announcements-notifier/internal/config"
	"github.com/wtfbrubs/oci-announcements-notifier/internal/notifier"
	"github.com/wtfbrubs/oci-announcements-notifier/internal/state"
)

var version = "dev"

func main() {
	configPath := flag.String("config", "/etc/notifier/config.yaml", "path to config file")
	dryRun := flag.Bool("dry-run", false, "log Teams payloads instead of sending; do not persist state")
	fake := flag.Bool("fake", false, "inject one synthetic announcement per tenancy (skips OCI API) — for validating Teams rendering")
	logFormat := flag.String("log-format", "json", "log format: json|text")
	printVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *printVersion {
		fmt.Println(version)
		return
	}

	log := newLogger(*logFormat)
	log.Info("starting", "version", version, "dry_run", *dryRun)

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

	r := notifier.New(cfg, st, log, *dryRun, *fake)
	if err := r.Run(ctx); err != nil {
		log.Error("run failed", "err", err)
		os.Exit(1)
	}
	log.Info("done", "tenancies", len(cfg.Tenancies))
}

func newLogger(format string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: slog.LevelInfo}
	if format == "text" {
		return slog.New(slog.NewTextHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts))
}
