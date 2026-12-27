package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/sklinkert/igmarkets"
	"github.com/sklinkert/igmarkets/examples/internal/env"
)

var conf struct {
	igAPIURL     string
	igIdentifier string
	igAPIKey     string
	igPassword   string
	igAccountID  string
	epics        []string
}

func main() {
	conf.epics = env.List("EPICS", []string{"CS.D.EURUSD.MINI.IP", "CS.D.BITCOIN.CFD.IP"})
	conf.igAPIURL = env.String("IG_API_URL", igmarkets.DemoAPIURL)
	conf.igIdentifier = env.String("IG_IDENTIFIER", "")
	conf.igAPIKey = env.String("IG_API_KEY", "")
	conf.igPassword = env.String("IG_PASSWORD", "")
	conf.igAccountID = env.String("IG_ACCOUNT", "")

	var ctx = context.Background()

	for {
		igHandle := igmarkets.New(conf.igAPIURL, conf.igAPIKey, conf.igAccountID, conf.igIdentifier, conf.igPassword)
		if err := igHandle.Login(ctx); err != nil {
			slog.Error("login failed", "error", err)
			os.Exit(1)
		}

		lsConn, err := igHandle.NewLightStreamerConnection(ctx)
		if err != nil {
			slog.Error("creating lightstreamer connection failed", "error", err)
			os.Exit(1)
		}

		err = igHandle.Login(ctx)

		if err != nil {
			slog.Error("login failed", "error", err)
			os.Exit(1)
		}

		tickChan, err := lsConn.SubscribeChartTicks(ctx, 100, conf.epics...)
		if err != nil {
			slog.Error("open stream failed", "error", err)
		}

		for tick := range tickChan {
			slog.Info("tick received", "tick", tick)
		}

		slog.Info("server closed stream, restarting")
	}
}
