package main

import (
	"context"
	"fmt"
	"github.com/sklinkert/igmarkets"
	"github.com/sklinkert/igmarkets/examples/internal/env"
	"os"
	"time"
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

	from := time.Now().AddDate(0, 0, -30) // 30 days ago
	to := time.Now()

	activity, err := ig.GetActivity(ctx, from, to)
	checkErr(err)

	for _, activity := range activity.Activities {
		fmt.Printf("Activity: dealID: %s\n", activity.DealID)
		for _, action := range activity.Details.Actions {
			fmt.Printf("\t\tAction: ActionType=%s DealId=%s\n", action.ActionType, action.AffectedDealId)
		}
	}
}
