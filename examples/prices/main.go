package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"

	"github.com/sklinkert/igmarkets"
	"github.com/sklinkert/igmarkets/examples/internal/env"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	ig := igmarkets.New(
		env.String("IG_API_URL", igmarkets.DemoAPIURL),
		env.String("IG_API_KEY", ""),
		env.String("IG_ACCOUNT", ""),
		env.String("IG_IDENTIFIER", ""),
		env.String("IG_PASSWORD", ""),
	)

	conn, err := ig.NewLightStreamerConnection(ctx)
	if err != nil {
		slog.Error("connecting failed", "error", err)
		os.Exit(1)
	}
	defer conn.Close()

	prices, err := conn.SubscribePrices(ctx, 100, env.List("EPICS", []string{"CS.D.EURUSD.MINI.IP"})...)
	if err != nil {
		slog.Error("subscribing failed", "error", err)
		os.Exit(1)
	}
	for price := range prices {
		slog.Info("price received", "epic", price.Epic, "time", price.Time, "bid", price.Bid, "ask", price.Ask,
			"dealing_flag", price.DealingFlag, "raw", price.RawUpdate)
	}
}
