package igmarkets

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestMarketState_ParseRoundTrip(t *testing.T) {
	for state := CLOSED; state <= SUSPENDED; state++ {
		if got := MarketState(0).Parse(state.String()); got != state {
			t.Errorf("%s parsed as %s", state, got)
		}
	}
	if got := MarketState(0).Parse("SUSPENDED"); got != SUSPENDED {
		t.Errorf("got %s", got)
	}
	if got := MarketState(0).Parse("garbage"); got != UNKNOWN_MARKET_STATE {
		t.Errorf("got %s", got)
	}
}

func TestParseUpdate_MarketTick(t *testing.T) {
	london, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(london).Truncate(time.Second)
	tick := MarketTick{Epic: "E", High: 9, Low: 8}

	update := fmt.Sprintf("1.5|1.6|0.1|0.2|%s|1|1.4|^2|TRADEABLE", now.Format("15:04:05"))
	if err := parseUpdate(nil, update, "Epic", reflect.ValueOf(&tick)); err != nil {
		t.Fatal(err)
	}

	if !tick.Time.Equal(now) {
		t.Errorf("got time %s, want %s", tick.Time, now)
	}
	tick.Time = time.Time{}
	want := MarketTick{Epic: "E", Bid: 1.5, Ask: 1.6, Change: 0.1, ChangePercent: 0.2, MarketDelay: true, MidOpen: 1.4, High: 9, Low: 8, MarketState: TRADEABLE}
	if tick != want {
		t.Errorf("got  %+v\nwant %+v", tick, want)
	}

	if err := parseUpdate(nil, "^2|0.3|^3|1.7", "Epic", reflect.ValueOf(&tick)); err != nil {
		t.Fatal(err)
	}
	if tick.Change != 0.3 || tick.MidOpen != 1.7 {
		t.Errorf("fields after skips: got %+v", tick)
	}

	if err := parseUpdate(nil, "|2|^3|0", "Epic", reflect.ValueOf(&tick)); err != nil {
		t.Fatal(err)
	}
	if tick.Bid != 1.5 || tick.Ask != 2 || tick.MarketDelay {
		t.Errorf("got %+v", tick)
	}
}

func TestParseUpdate_ChartCandle(t *testing.T) {
	var candle ChartCandle
	if err := parseUpdate(nil, "1700000000123|^19|1|42", "Epic", reflect.ValueOf(&candle)); err != nil {
		t.Fatal(err)
	}
	if candle.UpdateTime.UnixMilli() != 1700000000123 || !candle.Consolidated || candle.ConsolidatedTickCount != 42 {
		t.Errorf("got %+v", candle)
	}
}

func TestParseUpdate_Malformed(t *testing.T) {
	for name, update := range map[string]string{
		"not a number":    "abc",
		"bad skip count":  "^x",
		"too many fields": "^10|1",
		"bad time":        "^4|25:99:99",
		"bad bool":        "^5|x",
	} {
		t.Run(name, func(t *testing.T) {
			if err := parseUpdate(nil, update, "Epic", reflect.ValueOf(&MarketTick{})); err == nil {
				t.Error("got no error")
			}
		})
	}
}

func TestParseUpdate_TradeUpdate(t *testing.T) {
	var trade TradeUpdate
	parse := func(update string) {
		t.Helper()
		if err := parseUpdate(nil, update, "AccountID", reflect.ValueOf(&trade)); err != nil {
			t.Fatal(err)
		}
	}

	parse(`{"dealId":"D1","reason":"100%25 a%7Cb + c"}|#|#`)
	if trade.Confirms == nil || trade.Confirms.DealID != "D1" || trade.Confirms.Reason != "100% a|b + c" {
		t.Fatalf("got %+v", trade.Confirms)
	}

	parse(`#|{"dealId":"D2"}|{}`)
	if trade.Confirms != nil {
		t.Errorf("old confirmation delivered again: %+v", trade.Confirms)
	}
	if trade.OpenPositionUpdate == nil || trade.OpenPositionUpdate.DealID != "D2" || trade.WorkingOrderUpdate == nil {
		t.Errorf("got %+v", trade)
	}

	parse(`^1|#`)
	if trade.OpenPositionUpdate != nil || trade.WorkingOrderUpdate == nil {
		t.Errorf("null after skip: got %+v", trade)
	}
}

func TestLightStreamer_AllStreams(t *testing.T) {
	srv := newFakeServer(t)
	ls, session := connect(t, srv)

	checkStream(t, session, "CHART:E:TICK", "1.5",
		func(ctx context.Context) (<-chan ChartTick, error) { return ls.SubscribeChartTicks(ctx, 1, "E") },
		ls.UnsubscribeChartTicks, func(u ChartTick) bool { return u.Epic == "E" && u.Bid == 1.5 && u.RawUpdate == "1.5" })
	checkStream(t, session, "PRICE:ACC:E", "1.5|1.6",
		func(ctx context.Context) (<-chan PriceTick, error) { return ls.SubscribePrices(ctx, 1, "E") },
		ls.UnsubscribePrices, func(u PriceTick) bool {
			return u.Epic == "E" && u.Bid == 1.5 && u.Ask == 1.6 && u.RawUpdate == "1.5|1.6" && !u.RecvTime.IsZero()
		})
	checkStream(t, session, "CHART:E:1MINUTE", "|7",
		func(ctx context.Context) (<-chan ChartCandle, error) {
			return ls.SubscribeChartCandles(ctx, 1, "1MINUTE", "E")
		},
		ls.UnsubscribeChartCandles, func(u ChartCandle) bool { return u.Epic == "E" && u.Scale == "1MINUTE" && u.LastTradedVolume == 7 })
	checkStream(t, session, "TRADE:ACC", `{"dealId":"D"}`,
		func(ctx context.Context) (<-chan TradeUpdate, error) { return ls.SubscribeTradeUpdates(ctx, 1, "ACC") },
		ls.UnsubscribeTradeUpdates, func(u TradeUpdate) bool { return u.AccountID == "ACC" && u.Confirms.DealID == "D" })
	checkStream(t, session, "MARKET:E", "1.5",
		func(ctx context.Context) (<-chan MarketTick, error) { return ls.SubscribeMarkets(ctx, 1, "E") },
		ls.UnsubscribeMarkets, func(u MarketTick) bool { return u.Epic == "E" && u.Bid == 1.5 && !u.RecvTime.IsZero() })
	within(t, "close", ls.Close)
}

func checkStream[T any](t *testing.T, session *fakeSession, group, update string,
	subscribe func(context.Context) (<-chan T, error), unsubscribe func(<-chan T) error, valid func(T) bool) {
	t.Helper()
	var ch <-chan T
	within(t, "subscribe "+group, func() (err error) {
		ch, err = subscribe(t.Context())
		return err
	})
	id := session.subID(group)
	session.send("U,"+id+",2,1", "U,"+id+",0,1", "U,"+id+",x,1", "U,"+id+",1,^x", "U,"+id, "U,"+id+",1,"+update)
	if got := receive(t, ch, group); !valid(got) {
		t.Errorf("%s: got %+v", group, got)
	}
	within(t, "unsubscribe "+group, func() error { return unsubscribe(ch) })
	waitClosed(t, ch, group)
	within(t, "second unsubscribe "+group, func() error {
		if err := unsubscribe(ch); err == nil {
			return fmt.Errorf("got no error")
		}
		return nil
	})
}

func TestLightStreamer_IgnoresUnusableMessages(t *testing.T) {
	srv := newFakeServer(t)
	ls, session := connect(t, srv)
	ticks := subscribeMarket(t, ls, "E")
	session.send("SYNC", "SYNC,x", "SYNC,0", "END", "END,40,x", "END,1,x", "SUBOK", "UNSUB", "REQERR", "WHAT,1", "PROBE")
	expectTick(t, session, ticks, "E")
	within(t, "close", ls.Close)
}

func TestLightStreamer_UnsubscribeWithFullBuffer(t *testing.T) {
	srv := newFakeServer(t)
	ls, session := connect(t, srv)
	var ticks <-chan MarketTick
	within(t, "subscribe", func() (err error) {
		ticks, err = ls.SubscribeMarkets(t.Context(), 1, "E")
		return err
	})
	update := "U," + session.subID("MARKET:E") + ",1,1"
	session.send(update, update, update)

	within(t, "unsubscribe", func() error { return ls.UnsubscribeMarkets(ticks) })
	waitClosed(t, ticks, "ticks")
	within(t, "close", ls.Close)
}

func TestLightStreamer_AbandonedSubscribeDoesNotBlockOthers(t *testing.T) {
	srv := newFakeServer(t)
	ls, session := connect(t, srv)
	ticks := subscribeMarket(t, ls, "E")

	ctx, cancel := context.WithCancel(t.Context())
	srv.beforeSubOK = func(string) { cancel(); time.Sleep(50 * time.Millisecond) }
	if _, err := ls.SubscribeMarkets(ctx, 0, "ABANDONED"); err == nil {
		t.Fatal("got no error")
	}
	id := session.subID("MARKET:ABANDONED")
	for id == "" {
		time.Sleep(time.Millisecond)
		id = session.subID("MARKET:ABANDONED")
	}
	session.send("U,"+id+",1,1", "U,"+id+",1,2")
	expectTick(t, session, ticks, "E")
	if got := receive(t, srv.unsubscribed, "cleanup"); got != id {
		t.Errorf("unsubscribed %s, want %s", got, id)
	}
	within(t, "close", ls.Close)
}

func TestLightStreamer_RetriesWhenResubscribeIsRejected(t *testing.T) {
	srv := newFakeServer(t)
	ls, session := connect(t, srv)
	first, second := subscribeMarket(t, ls, "FIRST"), subscribeMarket(t, ls, "SECOND")

	srv.rejections.Store(1)
	_ = session.conn.Close()
	receive(t, srv.sessions, "rejected reconnect")
	session = receive(t, srv.sessions, "second reconnect")

	expectTick(t, session, first, "FIRST")
	expectTick(t, session, second, "SECOND")
	if session.subID("MARKET:FIRST") == session.subID("MARKET:SECOND") {
		t.Error("subscriptions share an ID")
	}
	within(t, "close", ls.Close)
}

func TestLightStreamer_ConnectErrors(t *testing.T) {
	for name, replies := range map[string]map[string]string{
		"unexpected wsok reply":    {"wsok": "NO"},
		"session refused":          {"create_session": "CONERR,1,Invalid credentials"},
		"incomplete session reply": {"create_session": "CONOK,SESSION"},
	} {
		t.Run(name, func(t *testing.T) {
			srv := newFakeServer(t)
			srv.replies = replies
			ig := New(DemoAPIURL, "", "", "", "")
			ig.APIURL = srv.URL
			if _, err := ig.NewLightStreamerConnection(t.Context()); err == nil {
				t.Error("got no error")
			}
		})
	}

	t.Run("login refused", func(t *testing.T) {
		ig := newRESTClient(t, func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "", http.StatusForbidden) })
		if _, err := ig.NewLightStreamerConnection(t.Context()); err == nil {
			t.Error("got no error")
		}
	})
	t.Run("no websocket", func(t *testing.T) {
		ig := newRESTClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/lightstreamer" {
				http.Error(w, "maintenance", http.StatusServiceUnavailable)
				return
			}
			_, _ = fmt.Fprintf(w, `{"lightstreamerEndpoint":"http://%s"}`, r.Host)
		})
		if _, err := ig.NewLightStreamerConnection(t.Context()); err == nil || !strings.Contains(err.Error(), "maintenance") {
			t.Errorf("got error %v", err)
		}
	})
}

func TestLightStreamer_DatesOldTimesFromPriceHistory(t *testing.T) {
	srv := newFakeServer(t)
	ls, session := connect(t, srv)
	ticks := subscribeMarket(t, ls, "E")

	// 23:30 UTC is already the next day in London during summer time
	london, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Now().In(london).Add(-2 * time.Hour).Format("15:04:05")
	want, err := time.ParseInLocation(time.DateTime, "2024-07-03 "+clock, london)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		session.send("U," + session.subID("MARKET:E") + ",1,^4|" + clock)
		if got := receive(t, ticks, "tick").Time; !got.Equal(want) {
			t.Errorf("got %s, want %s", got, want)
		}
	}
	if got := srv.priceCalls.Load(); got != 1 {
		t.Errorf("fetched prices %d times, want 1", got)
	}
	within(t, "close", ls.Close)
}

func TestNew_AcceptsOnlyKnownURLs(t *testing.T) {
	New(LiveAPIURL, "", "", "", "")
	defer func() {
		if recover() == nil {
			t.Error("unknown URL accepted")
		}
	}()
	New("https://example.com", "", "", "", "")
}

func TestLightStreamer_DatesOldTimesWhenPriceLookupFails(t *testing.T) {
	srv := newFakeServer(t)
	srv.pricesFail.Store(true)
	ls, session := connect(t, srv)
	ticks := subscribeMarket(t, ls, "E")

	london, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	for _, age := range []time.Duration{2 * time.Hour, 23 * time.Hour} {
		want := time.Now().In(london).Add(-age).Truncate(time.Second)
		session.send("U," + session.subID("MARKET:E") + ",1,^4|" + want.Format("15:04:05"))
		if got := receive(t, ticks, "tick").Time; !got.Equal(want) {
			t.Errorf("got %s, want %s", got, want)
		}
	}
	if got := srv.priceCalls.Load(); got != 1 {
		t.Errorf("fetched prices %d times, want 1", got)
	}
	within(t, "close", ls.Close)
}

func TestParseUpdate_NullKeepsLastPrice(t *testing.T) {
	tick := MarketTick{Bid: 1.5, Ask: 1.6}
	if err := parseUpdate(nil, "#|$", "Epic", reflect.ValueOf(&tick)); err != nil {
		t.Fatal(err)
	}
	if tick.Bid != 1.5 || tick.Ask != 1.6 {
		t.Errorf("got %+v", tick)
	}
}

func TestLightStreamer_SlowConsumerDoesNotDelayOthers(t *testing.T) {
	srv := newFakeServer(t)
	ls, session := connect(t, srv)
	var trades <-chan TradeUpdate
	within(t, "subscribe trades", func() (err error) {
		trades, err = ls.SubscribeTradeUpdates(t.Context(), 0, "ACC")
		return err
	})
	ticks := subscribeMarket(t, ls, "E")

	const count = maxPendingUpdates + 100
	updates := make([]string, count)
	for i := range updates {
		updates[i] = fmt.Sprintf(`U,%s,1,{"dealId":"%d"}`, session.subID("TRADE:ACC"), i)
	}
	session.send(updates...)
	expectTick(t, session, ticks, "E")

	for i := range count {
		if got := receive(t, trades, "trade").Confirms.DealID; got != fmt.Sprint(i) {
			t.Fatalf("got trade %s, want %d", got, i)
		}
	}
	within(t, "close", ls.Close)
	waitClosed(t, trades, "trades")
}

func TestForwardUpdates_DropsOldestAtLimit(t *testing.T) {
	sub := makeNewSubscription[MarketTick]([]string{"E"}, 0)
	go forwardUpdates(&sub, 3)
	for bid := range 5 {
		deliver(&sub, MarketTick{Bid: float64(bid)})
	}
	for want := 2; want < 5; want++ {
		if got := receive(t, sub.channel, "tick").Bid; got != float64(want) {
			t.Errorf("got %v, want %d", got, want)
		}
	}
	close(sub.stopped)
	waitClosed(t, sub.channel, "ticks")
}

func TestLastPriceTime_Caching(t *testing.T) {
	price := `{"prices":[{"snapshotTimeUTC":"2024-01-02T03:04:05"}]}`
	for name, tt := range map[string]struct {
		response string
		lifetime time.Duration
		wantErr  bool
	}{
		"found":        {price, time.Hour, false},
		"no prices":    {`{"prices":[]}`, 5 * time.Minute, true},
		"invalid time": {`{"prices":[{"snapshotTimeUTC":"x"}]}`, 5 * time.Minute, true},
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			ig := newRESTClient(t, func(w http.ResponseWriter, _ *http.Request) {
				calls++
				_, _ = fmt.Fprint(w, tt.response)
			})
			ls := &LightStreamerConnection{ig: ig, ctx: t.Context(), lastPriceTimes: make(map[string]priceTimeLookup)}
			now := time.Now()
			for i, step := range []struct {
				age       time.Duration
				wantCalls int
			}{{0, 1}, {tt.lifetime - time.Second, 1}, {tt.lifetime, 2}} {
				got, err := ls.lastPriceTime("E", now.Add(step.age))
				if (err != nil) != tt.wantErr || got.IsZero() != tt.wantErr {
					t.Errorf("step %d: got %s, error %v", i, got, err)
				}
				if calls != step.wantCalls {
					t.Errorf("step %d: %d lookups, want %d", i, calls, step.wantCalls)
				}
			}
		})
	}
}

func TestParseUpdate_PriceTick(t *testing.T) {
	tick := PriceTick{Epic: "E"}
	parse := func(update string) {
		t.Helper()
		if err := parseUpdate(nil, update, "Epic", reflect.ValueOf(&tick)); err != nil {
			t.Fatal(err)
		}
	}

	parse("1.5|1.6|100|200|BQ|AQ|1.4|1.9|1.1|0.1|7.1|1700000000123|1|DEAL         ")
	want := PriceTick{Epic: "E", Time: time.UnixMilli(1700000000123), Delayed: true, Bid: 1.5, Ask: 1.6, BidSize: 100, AskSize: 200,
		BidQuoteID: "BQ", AskQuoteID: "AQ", MidOpen: 1.4, High: 1.9, Low: 1.1, Change: 0.1, ChangePercent: 7.1, DealingFlag: DealingFlagDeal}
	if tick != want {
		t.Errorf("got  %+v\nwant %+v", tick, want)
	}

	parse("#|1.7|^2|#|^8|SUSPEND      ")
	want.Ask, want.BidQuoteID, want.DealingFlag = 1.7, "", DealingFlagSuspend
	if tick != want {
		t.Errorf("after partial update:\ngot  %+v\nwant %+v", tick, want)
	}
}

func TestLightStreamer_PricesSurviveReconnect(t *testing.T) {
	srv := newFakeServer(t)
	ls, session := connect(t, srv)
	var prices <-chan PriceTick
	within(t, "subscribe", func() (err error) {
		prices, err = ls.SubscribePrices(t.Context(), 1, "A", "B")
		return err
	})
	_ = session.conn.Close()
	session = receive(t, srv.sessions, "reconnect")

	const group = "PRICE:ACC:A PRICE:ACC:B"
	for deadline := time.Now().Add(testTimeout); session.subID(group) == ""; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("prices not subscribed again")
		}
	}
	session.send("U," + session.subID(group) + ",2,3")
	if got := receive(t, prices, "price"); got.Epic != "B" || got.Bid != 3 {
		t.Errorf("got %+v", got)
	}
	within(t, "close", ls.Close)
	waitClosed(t, prices, "prices")
}
