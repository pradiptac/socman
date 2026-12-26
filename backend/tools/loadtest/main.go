// Command loadtest fills a throwaway database with a large customer base and uses it like many people at
// once. See docs/operations/load-test.md. It refuses databases whose name does not end in _load.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "loadtest:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var o options
	flag.IntVar(&o.societies, "societies", 200, "fill: how many societies")
	flag.IntVar(&o.units, "units", 250, "fill: units in each society")
	flag.IntVar(&o.months, "months", 12, "fill: months of bills")
	flag.IntVar(&o.people, "people", 1000, "run: people at the same time")
	flag.DurationVar(&o.length, "for", time.Minute, "run: how long to measure")
	flag.DurationVar(&o.think, "think", 8*time.Second, "run: mean time between two pages of one person")
	flag.StringVar(&o.url, "url", "http://localhost:18081", "run: address of the API")
	flag.BoolVar(&o.strict, "strict", true, "run: fail when a target is missed")
	flag.Parse()
	if len(flag.Args()) != 1 {
		return errors.New("say fill or run")
	}

	cfg, err := pgxpool.ParseConfig(os.Getenv("LOAD_DATABASE_URL"))
	if err != nil {
		return errors.New("LOAD_DATABASE_URL is not a database address")
	}
	if !strings.HasSuffix(cfg.ConnConfig.Database, "_load") {
		return errors.New("LOAD_DATABASE_URL must name a database that ends in _load")
	}
	admin, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer admin.Close()
	switch flag.Arg(0) {
	case "fill":
		return fill(ctx, admin, o)
	case "run":
		return use(ctx, admin, o)
	}
	return errors.New("say fill or run")
}

type options struct {
	societies, units, months, people int
	length, think                    time.Duration
	url                              string
	strict                           bool
}
