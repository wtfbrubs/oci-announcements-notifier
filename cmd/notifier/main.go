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
)

var version = "dev"

func main() {
	configPath := flag.String("config", "/etc/notifier/config.yaml", "path to globals config file")
	tenanciesDir := flag.String("tenancies-dir", "/etc/notifier/tenancies", "directory of per-tenancy YAML files")
	dryRun := flag.Bool("dry-run", false, "log payloads instead of sending")
	fake := flag.Bool("fake", false, "inject one synthetic announcement per tenancy (skips OCI API) — for validating rendering")
	lookback := flag.Duration("lookback", 0, "override config lookback window (e.g. 35m). Only announcements created in this window are considered.")
	logFormat := flag.String("log-format", "json", "log format: json|text")
	printVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *printVersion {
		fmt.Println(version)
		return
	}

	log := newLogger(*logFormat)
	log.Info("starting", "version", version, "dry_run", *dryRun)

	cfg, err := config.LoadWithTenancies(*configPath, *tenanciesDir)
	if err != nil {
		log.Error("load config", "err", err)
		os.Exit(1)
	}
	if *lookback > 0 {
		cfg.Lookback = *lookback
	}
	log.Info("effective config",
		"lookahead_days", cfg.LookaheadDays,
		"lookback", cfg.Lookback.String(),
		"tenancies", len(cfg.Tenancies),
	)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	r := notifier.New(cfg, log, *dryRun, *fake)
	if err := r.Run(ctx); err != nil {
		log.Error("run failed", "err", err)
		os.Exit(1)
	}
	log.Info("done")
}

func newLogger(format string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: slog.LevelInfo}
	if format == "text" {
		return slog.New(slog.NewTextHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts))
}
