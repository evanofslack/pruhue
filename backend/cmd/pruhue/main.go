// Command pruhue runs the server and its maintenance tasks.
//
//	pruhue [serve]                 run the api, web app and scraper
//	pruhue scrape [flags]          check the source pages once
//	pruhue backfill                fetch and apply every source page
//	pruhue frame new|config        prepare a frame for flashing
//	pruhue seed [flags]            fill a dev database with made-up sightings
//	pruhue clue [-cutoffs]         rank nights for clue par, print its spread
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/evanofslack/pruhue/config"
	"github.com/evanofslack/pruhue/history"
	"github.com/evanofslack/pruhue/scrape"
	"github.com/evanofslack/pruhue/server"
	"github.com/evanofslack/pruhue/store"
	"github.com/joho/godotenv"
)

// version is set at build time with -ldflags "-X main.version=…".
var version = "dev"

func main() {
	if err := godotenv.Load(); err == nil {
		slog.Info("loaded .env")
	}
	setupLogging()

	cmd, args := "serve", []string{}
	if len(os.Args) > 1 {
		cmd, args = os.Args[1], os.Args[2:]
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch cmd {
	case "serve":
		err = serve(ctx)
	case "scrape":
		err = scrapeCmd(ctx, args, false)
	case "backfill":
		err = scrapeCmd(ctx, args, true)
	case "render":
		err = renderCmd(ctx, args)
	case "invite":
		err = inviteCmd(ctx, args)
	case "frame":
		err = frameCmd(ctx, args)
	case "seed":
		err = seedCmd(ctx, args)
	case "backup":
		err = backupCmd(ctx, args)
	case "clue":
		err = clueCmd(ctx, args)
	case "version", "--version":
		fmt.Println(version)
	case "help", "-h", "--help":
		usage()
	default:
		usage()
		err = fmt.Errorf("unknown command %q", cmd)
	}
	if err != nil {
		slog.Error(cmd, "error", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage: pruhue <command>

commands:
  serve      run the api, web app and scraper (default)
  scrape     check the source pages once (-dry-run, -force, -json, -url U, -delay D)
  backfill   fetch and apply every source page, ignoring what's cached
  render     draw a frame view to a png (-view, -date, -palette, -out)
  invite     make an invite link and QR code (-admin, -for-user NAME)
  frame new  prepare a frame's identity for flashing (-for-user NAME, -out FILE)
  frame config  the files to flash: -from FILE -wifi "SSID:password" … -out DIR
  backup     a consistent copy of the database, safe while serving (-out FILE)
  clue       rank the nights Prudle's clue ranker hasn't, then print clue par's spread (-cutoffs)
  seed       dev only: made-up people's sightings (-names Logan,Shiv -reset -seed N)
  version    print the version`)
}

func setupLogging() {
	level := slog.LevelInfo
	switch strings.ToLower(os.Getenv("LOG_LEVEL")) {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))
}

func openStore(ctx context.Context, cfg config.Config) (*store.Store, error) {
	st, err := store.Open(ctx, cfg.DatabasePath)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", cfg.DatabasePath, err)
	}
	return st, nil
}

func serve(ctx context.Context) error {
	cfg := config.Load()
	cfg.Version = version
	slog.Info("starting", "version", version, "base_url", cfg.BaseURL)
	st, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()

	// before the scraper starts: the schedule the site no longer shows, once
	// per database (no network; a failure here is the database's)
	done, applied, err := history.Apply(ctx, st, time.Now())
	if err != nil {
		return fmt.Errorf("history: %w", err)
	}
	if done {
		slog.Info("history imported", "name", history.Name, "added", applied.Added, "changed", applied.Changed, "removed", applied.Removed)
	}

	s := server.New(cfg, st)
	// practice rounds: built now, and after each scrape and clue pass
	build := make(chan struct{}, 1)
	buildPractice := func() {
		select {
		case build <- struct{}{}:
		default:
		}
	}
	go func() {
		for {
			if err := s.BuildPractice(ctx); err != nil && ctx.Err() == nil {
				slog.Error("practice rounds", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-build:
			}
		}
	}()
	// Prudle's clue ranker: a pass now and after each scrape
	kick := make(chan struct{}, 1)
	afterRun := func() {
		select {
		case kick <- struct{}{}:
		default:
		}
		buildPractice()
	}
	if cfg.LLMEnabled() {
		slog.Info("clue ranker on", "model", cfg.LLMModel, "endpoint", cfg.LLMEndpoint)
		loop := clueLoop(cfg, st)
		loop.AfterPass = buildPractice
		go loop.Run(ctx, kick)
	}
	if cfg.ScrapeEnabled {
		sc := scrape.New(st)
		sc.AfterRun = afterRun
		go sc.Every(ctx, cfg.ScrapeInterval)
		s.SetScraper(func(ctx context.Context) error {
			sc := scrape.New(st)
			sc.AfterRun = afterRun
			_, err := sc.Run(ctx, scrape.Options{})
			return err
		})
	}
	go cleanup(ctx, st, s.Now)
	var runErr error
	select {
	case runErr = <-s.Run():
	case <-ctx.Done():
	}
	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return errors.Join(runErr, s.Shutdown(shutdownCtx))
}

type urlList []string

func (u *urlList) String() string     { return strings.Join(*u, ",") }
func (u *urlList) Set(s string) error { *u = append(*u, s); return nil }

// scrapeCmd runs the scraper once and prints what it found.
func scrapeCmd(ctx context.Context, args []string, backfill bool) error {
	fs := flag.NewFlagSet("scrape", flag.ExitOnError)
	dry := fs.Bool("dry-run", false, "parse but don't write to the database")
	force := fs.Bool("force", backfill, "fetch every page, ignoring the sitemap's lastmod and etags")
	asJSON := fs.Bool("json", false, "print the parsed pages as json")
	var urls urlList
	fs.Var(&urls, "url", "check only this page (repeatable)")
	delay := fs.Duration("delay", scrape.CrawlDelay, "wait between pages (the site's robots.txt asks for 10s)")
	fs.Parse(args)

	cfg := config.Load()
	st, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.Close()

	sc := scrape.New(st)
	sc.Delay = *delay
	res, err := sc.Run(ctx, scrape.Options{Force: *force, DryRun: *dry, URLs: urls})
	if res == nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(res)
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	for _, p := range res.Pages {
		fmt.Fprintf(tw, "\n%s (%d, %s): %d nights\n", p.Title, p.Year, p.Program, len(p.Lightings))
		for _, l := range p.Lightings {
			colors := make([]string, len(l.Colors))
			for i, c := range l.Colors {
				colors[i] = string(c)
			}
			fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\n", l.Date, strings.Join(colors, ", "), l.Kind, l.Cause)
		}
	}
	tw.Flush()
	r := res.Run
	fmt.Printf("\npages %d, fetched %d, nights %d, added %d, changed %d, removed %d, warnings %d\n",
		r.Pages, r.Fetched, r.Items, r.Added, r.Changed, r.Removed, len(r.Warnings))
	for _, w := range r.Warnings {
		fmt.Println("  warning:", w)
	}
	if *dry {
		fmt.Println("(dry run: nothing written)")
	}
	return err
}

// cleanup deletes what has expired (sessions, invites, old audit rows) once a
// day, and keeps the request log to its size every hour.
func cleanup(ctx context.Context, st *store.Store, now func() time.Time) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for hour := 0; ; hour++ {
		if hour%24 == 0 {
			if err := st.DeleteExpired(ctx, now()); err != nil && ctx.Err() == nil {
				slog.Error("cleanup", "error", err)
			}
		}
		if err := st.TrimRequests(ctx, store.MaxRequests); err != nil && ctx.Err() == nil {
			slog.Error("trim the request log", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
