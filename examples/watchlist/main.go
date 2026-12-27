package main

import (
	"context"
	"fmt"
	"github.com/sklinkert/igmarkets"
	"github.com/sklinkert/igmarkets/examples/internal/env"
	"os"
)

func checkErr(err error) {
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

var conf struct {
	igAPIURL     string
	igIdentifier string
	igAPIKey     string
	igPassword   string
	igAccountID  string
	instrument   string
}

func main() {
	conf.instrument = env.String("INSTRUMENT", "CS.D.EURUSD.MINI.IP")
	conf.igAPIURL = env.String("IG_API_URL", igmarkets.DemoAPIURL)
	conf.igIdentifier = env.String("IG_IDENTIFIER", "")
	conf.igAPIKey = env.String("IG_API_KEY", "")
	conf.igPassword = env.String("IG_PASSWORD", "")
	conf.igAccountID = env.String("IG_ACCOUNT", "")

	var ctx = context.Background()

	ig := igmarkets.New(conf.igAPIURL, conf.igAPIKey, conf.igAccountID, conf.igIdentifier, conf.igPassword)
	err := ig.Login(ctx)
	checkErr(err)

	watchlistID, err := ig.CreateWatchlist(ctx, "example watchlist", []string{})
	checkErr(err)
	fmt.Printf("Watchlist created: %q\n", watchlistID)

	err = ig.AddToWatchlist(ctx, watchlistID, "CS.D.EURJPY.CFD.IP")
	checkErr(err)
	fmt.Println("Epic added")

	watchlist, err := ig.GetWatchlist(ctx, watchlistID)
	checkErr(err)
	fmt.Printf("Got watchlist: %v\n", watchlist)

	watchlists, err := ig.GetAllWatchlists(ctx)
	checkErr(err)
	for _, list := range *watchlists {
		fmt.Printf("Found watchlist: %v\n", list)
	}

	err = ig.DeleteFromWatchlist(ctx, watchlistID, "CS.D.EURJPY.CFD.IP")
	checkErr(err)
	fmt.Println("Epic deleted")

	err = ig.DeleteWatchlist(ctx, watchlistID)
	checkErr(err)
	fmt.Println("Watchlist deleted")
}
