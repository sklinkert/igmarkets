package igmarkets

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

const testTimeout = 10 * time.Second

type fakeSession struct {
	conn *websocket.Conn
	mu   sync.Mutex
	subs map[string]string // item group -> subscription ID
}

func (s *fakeSession) send(lines ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.conn.WriteMessage(websocket.TextMessage, []byte(strings.Join(lines, "\r\n")+"\r\n"))
}

func (s *fakeSession) subID(group string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.subs[group]
}

type fakeServer struct {
	*httptest.Server
	sessions     chan *fakeSession
	beforeSubOK  func(group string)
	replies      map[string]string // command -> reply that replaces the default one
	rejections   atomic.Int32      // number of upcoming subscriptions to reject
	unsubscribed chan string
	priceCalls   atomic.Int32
	pricesFail   atomic.Bool
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	srv := &fakeServer{sessions: make(chan *fakeSession, 100), unsubscribed: make(chan string, 1000)}
	mux := http.NewServeMux()
	mux.HandleFunc("/gateway/deal/session", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(SessionVersion2{LightstreamerEndpoint: srv.URL, CurrentAccountId: "ACC"})
	})
	mux.HandleFunc("/gateway/deal/prices/", func(w http.ResponseWriter, _ *http.Request) {
		srv.priceCalls.Add(1)
		if srv.pricesFail.Load() {
			http.Error(w, "allowance exceeded", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`{"prices":[{"snapshotTimeUTC":"2024-07-02T23:30:00"}]}`))
	})
	mux.HandleFunc("/lightstreamer", srv.serveStream)
	srv.Server = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func (srv *fakeServer) serveStream(w http.ResponseWriter, r *http.Request) {
	upgrader := websocket.Upgrader{Subprotocols: []string{LightstreamerProtocolVersion}}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	s := &fakeSession{conn: conn, subs: make(map[string]string)}
	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			return
		}
		command, params, _ := strings.Cut(string(msg), "\r\n")
		vals, _ := url.ParseQuery(params)
		if reply, ok := srv.replies[command]; ok {
			s.send(reply)
			continue
		}
		switch command {
		case "wsok":
			s.send("WSOK")
		case "create_session":
			if diffs, ok := vals["LS_supported_diffs"]; !ok || diffs[0] != "" {
				s.send("CONERR,0,client must opt out of diffs")
				continue
			}
			s.send("CONOK,SESSION,50000,5000,host")
		case "bind_session":
			srv.sessions <- s
		case "control":
			subID, group := vals.Get("LS_subId"), vals.Get("LS_group")
			wantAdapter := ""
			if strings.HasPrefix(group, "PRICE:") {
				wantAdapter = "Pricing"
			}
			switch {
			case vals.Get("LS_data_adapter") != wantAdapter:
				s.send(fmt.Sprintf("REQERR,%s,17,wrong data adapter", vals.Get("LS_reqId")))
			case vals.Get("LS_op") == "delete":
				s.send("UNSUB," + subID)
				select {
				case srv.unsubscribed <- subID:
				default:
				}
			case strings.Contains(group, "REJECT") || srv.rejections.Add(-1) >= 0:
				s.send(fmt.Sprintf("REQERR,%s,17,rejected", vals.Get("LS_reqId")))
			default:
				s.mu.Lock()
				s.subs[group] = subID
				s.mu.Unlock()
				if srv.beforeSubOK != nil {
					srv.beforeSubOK(group)
				}
				s.send(fmt.Sprintf("SUBOK,%s,1,1", subID))
			}
		}
	}
}

func receive[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v, ok := <-ch:
		if !ok {
			t.Fatalf("channel closed while waiting for %s", what)
		}
		return v
	case <-time.After(testTimeout):
		t.Fatalf("timed out waiting for %s", what)
		panic("unreachable")
	}
}

func within(t *testing.T, what string, f func() error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- f() }()
	if err := receive(t, done, what); err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

func waitClosed[T any](t *testing.T, ch <-chan T, what string) {
	t.Helper()
	timeout := time.After(testTimeout)
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return
			}
		case <-timeout:
			t.Fatalf("%s channel not closed", what)
		}
	}
}

func connect(t *testing.T, srv *fakeServer) (*LightStreamerConnection, *fakeSession) {
	t.Helper()
	ig := New(DemoAPIURL, "", "", "", "")
	ig.APIURL = srv.URL
	ls, err := ig.NewLightStreamerConnection(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return ls, receive(t, srv.sessions, "session")
}

func subscribeMarket(t *testing.T, ls *LightStreamerConnection, epic string) <-chan MarketTick {
	t.Helper()
	var ch <-chan MarketTick
	within(t, "subscribe "+epic, func() (err error) {
		ch, err = ls.SubscribeMarkets(t.Context(), 10, epic)
		return err
	})
	return ch
}

func expectTick(t *testing.T, s *fakeSession, ch <-chan MarketTick, epic string) {
	t.Helper()
	deadline := time.Now().Add(testTimeout)
	for s.subID("MARKET:"+epic) == "" {
		if time.Now().After(deadline) {
			t.Fatalf("%s not subscribed", epic)
		}
		time.Sleep(time.Millisecond)
	}
	s.send(fmt.Sprintf("U,%s,1,", s.subID("MARKET:"+epic)) + strings.Repeat("|", strings.Count(marketTickFields, " ")))
	if tick := receive(t, ch, "tick "+epic); tick.Epic != epic {
		t.Fatalf("got tick for %q, want %q", tick.Epic, epic)
	}
}

func TestLightStreamer_StaysUsableAcrossReconnects(t *testing.T) {
	for name, drop := range map[string]func(*fakeSession){
		"connection lost": func(s *fakeSession) { _ = s.conn.Close() },
		"LOOP message":    func(s *fakeSession) { s.send("LOOP,0") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			srv := newFakeServer(t)
			ls, session := connect(t, srv)
			ticks := subscribeMarket(t, ls, "FIRST")
			expectTick(t, session, ticks, "FIRST")

			for i := range 3 {
				drop(session)
				session = receive(t, srv.sessions, "reconnect")
				expectTick(t, session, ticks, "FIRST")

				epic := fmt.Sprintf("EPIC%d", i)
				added := subscribeMarket(t, ls, epic)
				expectTick(t, session, added, epic)
				within(t, "unsubscribe", func() error { return ls.UnsubscribeMarkets(added) })
				waitClosed(t, added, epic)
			}

			within(t, "close", ls.Close)
			waitClosed(t, ticks, "FIRST")
		})
	}
}

func TestLightStreamer_ConcurrentUseDuringReconnect(t *testing.T) {
	srv := newFakeServer(t)
	ls, session := connect(t, srv)
	ticks := subscribeMarket(t, ls, "FIRST")

	stop := make(chan struct{})
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Go(func() {
			for n := 0; ; n++ {
				select {
				case <-stop:
					return
				default:
				}
				ch, err := ls.SubscribeMarkets(t.Context(), 10, fmt.Sprintf("E%d-%d", i, n))
				if err != nil {
					continue // the connection dropped while subscribing
				}
				if err := ls.UnsubscribeMarkets(ch); err != nil {
					t.Errorf("unsubscribe: %v", err)
				}
			}
		})
	}
	for range 5 {
		time.Sleep(20 * time.Millisecond)
		_ = session.conn.Close()
		session = receive(t, srv.sessions, "reconnect")
	}
	close(stop)
	within(t, "workers", func() error { wg.Wait(); return nil })
	expectTick(t, session, ticks, "FIRST")
	within(t, "close", ls.Close)
}

func TestLightStreamer_RejectedSubscriptionIsNotRecreated(t *testing.T) {
	srv := newFakeServer(t)
	ls, session := connect(t, srv)
	ticks := subscribeMarket(t, ls, "FIRST")

	within(t, "rejected subscribe", func() error {
		if _, err := ls.SubscribeMarkets(t.Context(), 1, "REJECT"); err == nil || !strings.Contains(err.Error(), "rejected") {
			return fmt.Errorf("got error %v", err)
		}
		return nil
	})

	_ = session.conn.Close()
	session = receive(t, srv.sessions, "reconnect")
	expectTick(t, session, ticks, "FIRST")
	subscribeMarket(t, ls, "SECOND")
	within(t, "close", ls.Close)
}

func TestLightStreamer_CloseWithBlockedConsumer(t *testing.T) {
	srv := newFakeServer(t)
	ls, session := connect(t, srv)

	var trades <-chan TradeUpdate
	within(t, "subscribe trades", func() (err error) {
		trades, err = ls.SubscribeTradeUpdates(t.Context(), 0, "ACC")
		return err
	})
	session.send(fmt.Sprintf("U,%s,1,||", session.subID("TRADE:ACC")))

	within(t, "close", ls.Close)
	waitClosed(t, trades, "trades")
	within(t, "second close", ls.Close)
	if _, err := ls.SubscribeMarkets(t.Context(), 1, "X"); err == nil {
		t.Error("subscribe on closed connection succeeded")
	}
}

func TestLightStreamer_CloseWhileReconnecting(t *testing.T) {
	srv := newFakeServer(t)
	ls, session := connect(t, srv)
	ticks := subscribeMarket(t, ls, "FIRST")

	srv.Listener.Close()
	_ = session.conn.Close()
	time.Sleep(50 * time.Millisecond)

	within(t, "close", ls.Close)
	waitClosed(t, ticks, "FIRST")
}
