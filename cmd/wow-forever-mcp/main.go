// Command wow-forever-mcp is a local MCP server (stdio) for WoW Forever data
// from Blizzard's Battle.net API. Configuration comes from the environment
// only; see the README.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AImaginationLab/wow-forever-mcp/internal/blizzard"
	"github.com/AImaginationLab/wow-forever-mcp/internal/config"
	"github.com/AImaginationLab/wow-forever-mcp/internal/server"
	"github.com/AImaginationLab/wow-forever-mcp/internal/wow"
)

// version is set at release time with -ldflags "-X main.version=...".
var version = ""

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

// run starts the server on stdin/stdout. stdout carries only MCP messages;
// everything else goes to stderr.
func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(server.Name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	showVersion := fs.Bool("version", false, "print the version and exit")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: %s [-version]\n\nA local MCP server (stdio) for WoW Forever data. Configure it with environment\nvariables: BLIZZARD_CLIENT_ID, BLIZZARD_CLIENT_SECRET (required), WOW_REGION,\nWOW_DEFAULT_HOUSE, WOW_MAX_REQUESTS_PER_SECOND, WOW_MAX_REQUESTS_PER_HOUR,\nWOW_LOG_LEVEL. Secrets are never accepted as flags.\n", server.Name)
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, server.Name, resolveVersion())
		return 0
	}
	if fs.NArg() > 0 {
		fs.Usage()
		return 2
	}

	cfg, warnings, err := config.Load(getenv)
	if err != nil {
		fmt.Fprintf(stderr, "%s: configuration error:\n%v\n", server.Name, err)
		return 1
	}
	logger := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger) // packages without a logger (e.g. flight) log here: stderr
	for _, w := range warnings {
		logger.Warn(w)
	}
	endpoints, err := blizzard.RegionEndpoints(cfg.Region)
	if err != nil {
		logger.Error("configuration error", "error", err)
		return 1
	}
	client, err := blizzard.New(blizzard.Options{
		ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, Endpoints: endpoints,
		PerSecond: cfg.MaxPerSecond, PerHour: cfg.MaxPerHour, Logger: logger,
	})
	if err != nil {
		logger.Error("startup failed", "error", err)
		return 1
	}
	srv := server.New(server.Options{
		Service:      wow.New(client, cfg.Region, logger),
		DefaultHouse: cfg.DefaultHouse,
		Version:      resolveVersion(),
		Logger:       logger,
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger.Info("starting", "version", resolveVersion(), "region", cfg.Region,
		"max_per_second", cfg.MaxPerSecond, "max_per_hour", cfg.MaxPerHour, "default_house", cfg.DefaultHouse)
	if err := srv.Run(ctx, &mcp.StdioTransport{}); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("server stopped", "error", err)
		return 1
	}
	return 0
}

func resolveVersion() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}
