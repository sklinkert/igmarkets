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

	accounts, err := ig.GetAccounts(ctx)
	checkErr(err)

	for _, account := range accounts.Accounts {
		fmt.Printf("Account: %q\n", account.AccountId)
		fmt.Printf("Type: %q\n", account.AccountType)
		fmt.Printf("Balance: %f\n", account.Balance.Balance)
		fmt.Printf("Available: %f\n", account.Balance.Available)
		fmt.Printf("ProfitLoss: %f\n", account.Balance.ProfitLoss)
		fmt.Printf("Deposit: %f\n", account.Balance.Deposit)
		fmt.Printf("Status: %q\n", account.Status)
	}

	accountPreferences, err := ig.GetAccountPreferences(ctx)
	checkErr(err)
	fmt.Printf("TralingStopLossEnabled: %t\n", accountPreferences.TrailingStopsEnabled)
}
