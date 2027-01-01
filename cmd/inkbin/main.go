package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/foxymitya/inkbin/internal/assets"
	"github.com/foxymitya/inkbin/internal/config"
	"github.com/foxymitya/inkbin/internal/i18n"
	"github.com/foxymitya/inkbin/internal/scheduler"
	"github.com/foxymitya/inkbin/internal/server"
	"github.com/foxymitya/inkbin/internal/store"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "inkbin: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "version":
			fmt.Printf("inkbin %s (%s)\n", config.Version, config.ProjectURL)
			return nil
		case "i18n":
			return runI18n(args[1:])
		case "serve":
			return runServe(args[1:])
		}
	}
	return runServe(args)
}

func runI18n(args []string) error {
	if len(args) == 0 || args[0] != "check" {
		return fmt.Errorf("usage: inkbin i18n check")
	}
	cfg := config.Default()
	am := assets.NewManager(cfg.WorkDir)
	issues, err := i18n.Check(am.Lang)
	if err != nil {
		return fmt.Errorf("i18n check: %w", err)
	}
	if len(issues) > 0 {
		for _, issue := range issues {
			fmt.Fprintln(os.Stderr, " -", issue.String())
		}
		return fmt.Errorf("i18n check failed with %d issue(s)", len(issues))
	}
	fmt.Println("i18n check passed: all dictionaries are synchronized with en.json")
	return nil
}

func runServe(args []string) error {
	cfg := config.Default()
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.StringVar(&cfg.Addr, "addr", cfg.Addr, "HTTP listen address (e.g. :8080)")
	fs.StringVar(&cfg.DataDir, "data", cfg.DataDir, "Directory for SQLite database and runtime data")
	fs.StringVar(&cfg.Domain, "domain", cfg.Domain, "Public domain for Auto-HTTPS (optional)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if cfg.Domain != "" {
		cfg.SecureCook = true
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	am := assets.NewManager(cfg.WorkDir)
	bundle, err := i18n.Load(am.Lang)
	if err != nil {
		return fmt.Errorf("load i18n bundle: %w", err)
	}

	st, err := store.Open(ctx, cfg.DBPath())
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer func() {
		if err := st.Close(); err != nil {
			logger.Error("close store failed", "err", err)
		}
	}()

	sched := scheduler.New(st, 30*time.Second, logger)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		sched.Run(ctx)
	}()

	srv := server.New(cfg, st, am, bundle, logger)
	err = srv.ListenAndServe(ctx)
	stop()
	wg.Wait()
	return err
}
