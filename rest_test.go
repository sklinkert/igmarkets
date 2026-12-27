package igmarkets

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func newRESTClient(t *testing.T, handler http.HandlerFunc) *IGMarkets {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	ig := New(DemoAPIURL, "key", "account", "user", "secret")
	ig.APIURL = srv.URL
	ig.OAuthToken.AccessToken = "token"
	return ig
}

type endpointTest struct {
	name     string
	method   string
	uri      string
	version  string
	body     string
	response string
	call     func(context.Context, *IGMarkets) (any, error)
	want     any
	override string // expected _method header
}

func endpointTests() []endpointTest {
	from := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	to := from.Add(time.Hour)
	ref := `{"dealReference":"REF"}`
	wantRef := &DealReference{DealReference: "REF"}

	return []endpointTest{
		{name: "GetAccounts", method: "GET", uri: "/gateway/deal/accounts", version: "1", response: `{"accounts":[{"accountId":"A"}]}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) {
				r, err := ig.GetAccounts(ctx)
				if err != nil {
					return nil, err
				}
				return r.Accounts[0].AccountId, nil
			}, want: "A"},
		{name: "GetAccountPreferences", method: "GET", uri: "/gateway/deal/accounts/preferences", version: "1", response: `{"trailingStopsEnabled":true}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) { return ig.GetAccountPreferences(ctx) },
			want: &AccountsPreferences{TrailingStopsEnabled: true}},
		{name: "GetActivity", method: "GET", uri: "/gateway/deal/history/activity?detailed=true&from=2024-01-02T03%3A04%3A05&pageSize=500&to=2024-01-02T04%3A04%3A05", version: "3", response: `{"activities":[{"dealId":"D"}]}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) { return ig.GetActivity(ctx, from, to) },
			want: &ActivityResponse{Activities: []Activity{{DealID: "D"}}}},
		{name: "GetTransactions", method: "GET", uri: "/gateway/deal/history/transactions?from=2024-01-02T03:04:05&type=ALL&pageSize=0", version: "2", response: `{"transactions":[{"reference":"R"}]}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) { return ig.GetTransactions(ctx, "ALL", from) },
			want: &HistoryTransactionResponse{Transactions: []Transaction{{Reference: "R"}}}},
		{name: "MarketSearch", method: "GET", uri: "/gateway/deal/markets?searchTerm=S%26P+500", version: "1", response: `{"markets":[{"epic":"E"}]}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) { return ig.MarketSearch(ctx, "S&P 500") },
			want: &MarketSearchResponse{Markets: []MarketData{{Epic: "E"}}}},
		{name: "GetMarkets", method: "GET", uri: "/gateway/deal/markets/E", version: "3", response: `{"instrument":{"epic":"E","marketId":"M"}}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) { return ig.GetMarkets(ctx, "E") },
			want: &MarketsResponse{Instrument: Instrument{Epic: "E", MarketID: "M"}}},
		{name: "GetClientSentiment", method: "GET", uri: "/gateway/deal/clientsentiment/M", version: "1", response: `{"longPositionPercentage":60,"shortPositionPercentage":40}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) { return ig.GetClientSentiment(ctx, "M") },
			want: &ClientSentimentResponse{LongPositionPercentage: 60, ShortPositionPercentage: 40}},
		{name: "GetPositions", method: "GET", uri: "/gateway/deal/positions/", version: "2", response: `{"positions":[{"market":{"epic":"E"}}]}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) { return ig.GetPositions(ctx) },
			want: &PositionsResponse{Positions: []Position{{MarketData: MarketData{Epic: "E"}}}}},
		{name: "GetPriceHistory", method: "GET", uri: "/gateway/deal/prices/E?resolution=DAY&pageSize=100&max=5&from=2024-01-02T03:04:05&to=2024-01-02T04:04:05", version: "3", response: `{"prices":[{"snapshotTimeUTC":"2024-01-02T03:04:05"}]}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) {
				r, err := ig.GetPriceHistory(ctx, "E", ResolutionDay, 5, from, to)
				if err != nil {
					return nil, err
				}
				return r.Prices[0].SnapshotTimeUTCParsed, nil
			}, want: from},
		{name: "GetPrice", method: "GET", uri: "/gateway/deal/prices/E?resolution=SECOND&pageSize=100&max=1", version: "3", response: `{"instrumentType":"CURRENCIES"}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) { return ig.GetPrice(ctx, "E") },
			want: &PriceResponse{InstrumentType: "CURRENCIES"}},
		{name: "PlaceOTCOrder", method: "POST", uri: "/gateway/deal/positions/otc", version: "2", response: ref,
			body: `{"epic":"E","forceOpen":true,"orderType":"MARKET","currencyCode":"USD","direction":"BUY","expiry":"-","size":1.5,"trailingStop":false,"guaranteedStop":false}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) {
				return ig.PlaceOTCOrder(ctx, OTCOrderRequest{Epic: "E", ForceOpen: true, OrderType: OrderTypeMarket, CurrencyCode: "USD", Direction: DirectionBuy, Expiry: ExpiryNone, Size: 1.5})
			}, want: wantRef},
		{name: "UpdateOTCOrder", method: "PUT", uri: "/gateway/deal/positions/otc/D", version: "2", response: ref,
			body: `{"stopLevel":1,"limitLevel":2,"trailingStop":false}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) {
				return ig.UpdateOTCOrder(ctx, "D", OTCUpdateOrderRequest{StopLevel: 1, LimitLevel: 2})
			}, want: wantRef},
		{name: "CloseOTCPosition", method: "POST", override: "DELETE", uri: "/gateway/deal/positions/otc", version: "1", response: ref,
			body: `{"dealId":"D","direction":"SELL","orderType":"MARKET","size":1}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) {
				return ig.CloseOTCPosition(ctx, OTCPositionCloseRequest{DealID: "D", Direction: DirectionSell, OrderType: OrderTypeMarket, Size: 1})
			}, want: wantRef},
		{name: "DeletePositionsOTC", method: "POST", override: "DELETE", uri: "/gateway/deal/positions/otc", version: "1", response: ref,
			body: `{"dealId":"D","direction":"SELL","orderType":"MARKET","size":1}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) {
				return ig.DeletePositionsOTC(ctx, OTCOrderDeleteRequest{DealId: "D", Direction: DirectionSell, OrderType: OrderTypeMarket, Size: 1})
			}, want: wantRef},
		{name: "GetDealConfirmation", method: "GET", uri: "/gateway/deal/confirms/REF", version: "1", response: `{"dealId":"D","dealStatus":"ACCEPTED"}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) { return ig.GetDealConfirmation(ctx, "REF") },
			want: &OTCDealConfirmation{DealId: "D", DealStatus: "ACCEPTED"}},
		{name: "PlaceOTCWorkingOrder", method: "POST", uri: "/gateway/deal/workingorders/otc", version: "2", response: ref,
			body: `{"currencyCode":"USD","direction":"BUY","epic":"E","expiry":"-","forceOpen":false,"guaranteedStop":false,"level":3,"size":1,"type":"LIMIT"}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) {
				return ig.PlaceOTCWorkingOrder(ctx, OTCWorkingOrderRequest{CurrencyCode: "USD", Direction: DirectionBuy, Epic: "E", Expiry: ExpiryNone, Level: 3, Size: 1, Type: WorkingOrderTypeLimit})
			}, want: wantRef},
		{name: "GetOTCWorkingOrders", method: "GET", uri: "/gateway/deal/workingorders/", version: "2", response: `{"workingOrders":[{"workingOrderData":{"dealId":"D"}}]}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) { return ig.GetOTCWorkingOrders(ctx) },
			want: &WorkingOrders{WorkingOrders: []OTCWorkingOrder{{WorkingOrderData: WorkingOrderData{DealID: "D"}}}}},
		{name: "DeleteOTCWorkingOrder", method: "DELETE", uri: "/gateway/deal/workingorders/otc/D", version: "2", response: ref,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) { return ig.DeleteOTCWorkingOrder(ctx, "D") }, want: wantRef},
		{name: "CreateWatchlist", method: "POST", uri: "/gateway/deal/watchlists", version: "1", body: `{"epics":["E"],"name":"N"}`, response: `{"watchlistId":"W"}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) {
				return ig.CreateWatchlist(ctx, "N", []string{"E"})
			}, want: "W"},
		{name: "GetWatchlist", method: "GET", uri: "/gateway/deal/watchlists/W", version: "1", response: `{"markets":[{"epic":"E"}]}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) { return ig.GetWatchlist(ctx, "W") },
			want: &WatchlistData{Markets: []MarketData{{Epic: "E"}}}},
		{name: "GetAllWatchlists", method: "GET", uri: "/gateway/deal/watchlists", version: "1", response: `{"watchlists":[{"id":"W"}]}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) { return ig.GetAllWatchlists(ctx) },
			want: &[]Watchlist{{ID: "W"}}},
		{name: "AddToWatchlist", method: "PUT", uri: "/gateway/deal/watchlists/W", version: "1", body: `{"epic":"E"}`, response: `{}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) { return nil, ig.AddToWatchlist(ctx, "W", "E") }},
		{name: "DeleteFromWatchlist", method: "DELETE", uri: "/gateway/deal/watchlists/W/E", version: "1", response: `{}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) {
				return nil, ig.DeleteFromWatchlist(ctx, "W", "E")
			}},
		{name: "DeleteWatchlist", method: "DELETE", uri: "/gateway/deal/watchlists/W", version: "1", response: `{}`,
			call: func(ctx context.Context, ig *IGMarkets) (any, error) { return nil, ig.DeleteWatchlist(ctx, "W") }},
	}
}

func TestEndpoints(t *testing.T) {
	for _, tt := range endpointTests() {
		t.Run(tt.name, func(t *testing.T) {
			ig := newRESTClient(t, func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if r.Method != tt.method || r.RequestURI != tt.uri || string(body) != tt.body {
					t.Errorf("got %s %s %s\nwant %s %s %s", r.Method, r.RequestURI, body, tt.method, tt.uri, tt.body)
				}
				for header, want := range map[string]string{
					"VERSION": tt.version, "_method": tt.override, "Authorization": "Bearer token", "X-IG-API-KEY": "key", "IG-ACCOUNT-ID": "account",
				} {
					if got := r.Header.Get(header); got != want {
						t.Errorf("header %s = %q, want %q", header, got, want)
					}
				}
				_, _ = io.WriteString(w, tt.response)
			})
			got, err := tt.call(t.Context(), ig)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestEndpoints_ReturnErrors(t *testing.T) {
	for _, tt := range endpointTests() {
		t.Run(tt.name, func(t *testing.T) {
			ig := newRESTClient(t, func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, `{"errorCode":"nope"}`, http.StatusForbidden)
			})
			if _, err := tt.call(t.Context(), ig); err == nil || !strings.Contains(err.Error(), "403") {
				t.Errorf("status 403: got error %v", err)
			}

			ig.APIURL = "http://bad host"
			if _, err := tt.call(t.Context(), ig); err == nil {
				t.Error("invalid URL: got no error")
			}
		})
	}
}

func TestDoRequest_RejectsInvalidJSON(t *testing.T) {
	ig := newRESTClient(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<html>") })
	if _, err := ig.GetAccounts(t.Context()); err == nil {
		t.Error("got no error")
	}
}

func TestDeletePositionsOTC_DoesNotPrintOrder(t *testing.T) {
	ig := newRESTClient(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "{}") })
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = w
	_, err = ig.DeletePositionsOTC(t.Context(), OTCOrderDeleteRequest{DealId: "SECRET"})
	os.Stdout = stdout
	_ = w.Close()
	if err != nil {
		t.Fatal(err)
	}
	if out, _ := io.ReadAll(r); len(out) > 0 {
		t.Errorf("printed %q", out)
	}
}

func TestLogin(t *testing.T) {
	tests := map[string]struct {
		response string
		wantErr  bool
	}{
		"valid":               {`{"timezoneOffset":-5,"oauthToken":{"access_token":"new","expires_in":"11"}}`, false},
		"no token":            {`{"oauthToken":{"expires_in":"60"}}`, true},
		"expiry not a number": {`{"oauthToken":{"access_token":"new","expires_in":"x"}}`, true},
		"expiry too short":    {`{"oauthToken":{"access_token":"new","expires_in":"10"}}`, true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			ig := newRESTClient(t, func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if got := strings.TrimSpace(string(body)); got != `{"identifier":"user","password":"secret"}` {
					t.Errorf("got body %s", got)
				}
				if r.Header.Get("VERSION") != "3" || r.Header.Get("Authorization") != "" {
					t.Errorf("got headers %v", r.Header)
				}
				_, _ = io.WriteString(w, tt.response)
			})
			err := ig.Login(t.Context())
			if (err != nil) != tt.wantErr {
				t.Fatalf("got error %v", err)
			}
			if tt.wantErr {
				if ig.OAuthToken.AccessToken != "token" {
					t.Error("token replaced despite error")
				}
				return
			}
			if ig.OAuthToken.AccessToken != "new" {
				t.Errorf("got token %q", ig.OAuthToken.AccessToken)
			}
			if name, offset := time.Now().In(ig.TimeZone).Zone(); name != "UTC-5" || offset != -5*60*60 {
				t.Errorf("got zone %s with offset %ds", name, offset)
			}
		})
	}
}

func TestRefreshToken(t *testing.T) {
	tests := map[string]struct {
		response string
		wantErr  bool
	}{
		"valid":               {`{"access_token":"new","expires_in":"11"}`, false},
		"no token":            {`{"expires_in":"60"}`, true},
		"expiry not a number": {`{"access_token":"new","expires_in":"x"}`, true},
		"expiry too short":    {`{"access_token":"new","expires_in":"10"}`, true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			ig := newRESTClient(t, func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if got := strings.TrimSpace(string(body)); got != `{"refresh_token":"refresh"}` {
					t.Errorf("got body %s", got)
				}
				_, _ = io.WriteString(w, tt.response)
			})
			ig.OAuthToken.RefreshToken = "refresh"
			err := ig.RefreshToken(t.Context())
			if (err != nil) != tt.wantErr {
				t.Fatalf("got error %v", err)
			}
			if got := ig.OAuthToken.AccessToken; (got == "new") == tt.wantErr {
				t.Errorf("got token %q", got)
			}
		})
	}
}

func TestLoginVersion2_ReadsTokensFromHeaders(t *testing.T) {
	ig := newRESTClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("CST", "cst")
		w.Header().Set("X-SECURITY-TOKEN", "xst")
		_, _ = io.WriteString(w, `{"currentAccountId":"A"}`)
	})
	got, err := ig.LoginVersion2(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got.CSTToken != "cst" || got.XSTToken != "xst" || got.CurrentAccountId != "A" {
		t.Errorf("got %+v", got)
	}
}

func TestGetActivity_FollowsPages(t *testing.T) {
	from := time.Date(2024, 1, 2, 3, 0, 0, 0, time.UTC)
	call := func(lastNext string) (*ActivityResponse, []string, error) {
		var queries []string
		ig := newRESTClient(t, func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			queries = append(queries, q.Get("from")+" "+q.Get("to")+" "+q.Get("detailed")+" "+q.Get("pageSize"))
			next := `"/history/activity?version=3&from=2024-01-02T03:00:00&to=2024-01-02T03:30:00&detailed=true&pageSize=500"`
			if len(queries) > 1 {
				next = lastNext
			}
			_, _ = fmt.Fprintf(w, `{"activities":[{"dealId":"D%d"}],"metadata":{"paging":{"next":%s,"size":500}}}`, len(queries), next)
		})
		r, err := ig.GetActivity(t.Context(), from, from.Add(time.Hour))
		return r, queries, err
	}

	got, queries, err := call("null")
	if err != nil {
		t.Fatal(err)
	}
	if want := []Activity{{DealID: "D1"}, {DealID: "D2"}}; !reflect.DeepEqual(got.Activities, want) {
		t.Errorf("got %+v", got.Activities)
	}
	if want := []string{"2024-01-02T03:00:00 2024-01-02T04:00:00 true 500", "2024-01-02T03:00:00 2024-01-02T03:30:00 true 500"}; !reflect.DeepEqual(queries, want) {
		t.Errorf("got queries %q", queries)
	}

	if _, _, err := call(`"/history/activity?to=2024-01-02T03:30:00"`); err == nil {
		t.Error("endless paging: got no error")
	}
	if _, _, err := call(`":bad"`); err == nil {
		t.Error("invalid link: got no error")
	}
}
