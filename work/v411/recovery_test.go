package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

type localTransport func(*http.Request) (*http.Response, error)

func (f localTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func sampleBoard() map[string]any {
	return map[string]any{"seed": "X", "deck": "RED", "stake": "WHITE", "state": "SELECTING_HAND", "round_num": float64(2),
		"hand":  map[string]any{"cards": []any{map[string]any{"id": float64(1)}, map[string]any{"id": float64(2)}}},
		"round": map[string]any{"hands_left": float64(4), "discards_left": float64(2), "chips": float64(0)}}
}
func TestNoPhantomPlay(t *testing.T) {
	a, b := sampleBoard(), sampleBoard()
	x := arr(obj(b["hand"])["cards"])
	x[0], x[1] = x[1], x[0]
	if advanced(a, b, Action{Kind: APlay}) {
		t.Fatal("a changed hand order is not proof of a play")
	}
	obj(b["round"])["hands_left"] = float64(3)
	if !advanced(a, b, Action{Kind: APlay}) || advanced(a, b, Action{Kind: ADiscard}) {
		t.Fatal("lost play not distinguished from a discard")
	}
	b["bot_stats"] = map[string]any{"run_no": float64(2)}
	if advanced(a, b, Action{Kind: APlay}) {
		t.Fatal("manual restart with same seed counted as play")
	}
}
func TestPauseVsVictory(t *testing.T) {
	g := sampleBoard()
	d := map[string]any{"paused": true}
	g["bot_stats"] = d
	if !userPaused(g) {
		t.Fatal("manual pause ignored")
	}
	g["state"] = "ROUND_EVAL"
	g["won"] = true
	if !userPaused(g) {
		t.Fatal("manual pause during endless ignored")
	}
	d["win_screen"] = true
	if userPaused(g) {
		t.Fatal("stuck on win screen")
	}
}
func TestBossLossIsNotAVictory(t *testing.T) {
	g := sampleBoard()
	g["won"], g["state"], g["ante_num"], g["bot_stats"] = true, "GAME_OVER", float64(8), map[string]any{}
	if passedEight(g, false) {
		t.Fatal("ante eight loss miscounted as win")
	}
	g["state"] = "ROUND_EVAL"
	if !passedEight(g, false) {
		t.Fatal("missed win screen")
	}
	g["state"], g["won"] = "GAME_OVER", false
	if !passedEight(g, true) {
		t.Fatal("endless loss erased the clear")
	}
	g["ante_num"] = float64(9)
	if !passedEight(g, false) {
		t.Fatal("missed resumed endless run")
	}
}
func TestNoRetryAfterLostReply(t *testing.T) {
	// Play identical seeded games with and without three lost responses.
	// A lost reply is simulated AFTER the game has committed the move.
	save := skipWait
	skipWait = 0
	defer func() { skipWait = save }()
	play := func(fault string) []string {
		m := &mock{seed: 3478, g: NewSim(3478, DCheckered, 0)}
		var moves []string
		dropped := map[string]bool{}
		c := &client{url: "http://127.0.0.1"}
		c.hc.Transport = localTransport(func(req *http.Request) (*http.Response, error) {
			raw, _ := io.ReadAll(req.Body)
			var rpc map[string]any
			json.Unmarshal(raw, &rpc)
			req.Body = io.NopCloser(bytes.NewReader(raw))
			rec := httptest.NewRecorder()
			before := m.state()
			m.ServeHTTP(rec, req)
			method := str(rpc["method"])
			if method != "gamestate" {
				params, _ := json.Marshal(rpc["params"])
				moves = append(moves, method+string(params))
				if fault != "" && !dropped[method] && (method == "play" || method == "buy" || method == "cash_out") {
					dropped[method] = true
					if fault == "stale" {
						stale := httptest.NewRecorder()
						json.NewEncoder(stale).Encode(map[string]any{"id": rpc["id"], "result": before})
						return stale.Result(), nil
					}
					return nil, io.ErrUnexpectedEOF
				}
			}
			return rec.Result(), nil
		})
		raw, err := c.readCurrent()
		if err != nil {
			t.Fatal(err)
		}
		p := DefaultParams()
		p.Deals, p.Roll1, p.Roll2, p.Roll3 = 4, 3, 4, 8
		_, err = playLive(c, raw, 762, liveOpts{params: p, quiet: true})
		if err != nil {
			t.Fatal(err)
		}
		if fault != "" && len(dropped) != 3 {
			t.Fatalf("missing forced connection losses %v", dropped)
		}
		return moves
	}
	x := play("")
	for _, fault := range []string{"dropped", "stale"} {
		y := play(fault)
		if !reflect.DeepEqual(x, y) {
			t.Fatalf("%s reply recovery changed moves: %d vs %d", fault, len(x), len(y))
		}
	}
}
func TestChangedRunStopsRecovery(t *testing.T) {
	c := &client{url: "http://127.0.0.1"}
	c.hc.Transport = localTransport(func(req *http.Request) (*http.Response, error) {
		g := sampleBoard()
		g["seed"] = "Y"
		r := httptest.NewRecorder()
		json.NewEncoder(r).Encode(map[string]any{"result": g})
		return r.Result(), nil
	})
	if _, err := c.confirmChange(sampleBoard(), Action{Kind: APlay}); !errors.Is(err, errAnotherRun) {
		t.Fatalf("unexpected error %v", err)
	}
}

func TestReadReconnectIsNotAnActionRetry(t *testing.T) {
	c := &client{url: "http://127.0.0.1"}
	reads := 0
	c.hc.Transport = localTransport(func(req *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(req.Body)
		var call map[string]any
		json.Unmarshal(raw, &call)
		if str(call["method"]) != "gamestate" {
			t.Fatal("tried a write during recovery")
		}
		reads++
		return nil, io.ErrUnexpectedEOF
	})
	if _, err := c.readCurrent(); !errors.Is(err, errReadUnavailable) {
		t.Fatal(err)
	}
	if _, err := c.confirmChange(sampleBoard(), Action{Kind: APlay}); err == nil || errors.Is(err, errReadUnavailable) {
		t.Fatalf("unsafe reconnect allowed for an unconfirmed play: %v", err)
	}
	if reads != 6 {
		t.Fatalf("expected six reads, got %d", reads)
	}
}

func TestErosionCountsDestroyedCardsAndResume(t *testing.T) {
	g := ruleFixture(JMail, JIceCream, JTrading, JHalf, JErosion)
	g.Jokers[1].N = 75
	g.Jokers[2].Ed = EdFoil
	g.Hand = cs("KS AS QH TD 5S 3H 2H 2D")
	g.Hand[1].Enh = EGold
	for _, i := range []int{3, 6, 7} {
		g.Hand[i].Enh = ESteel
	}
	g.Hands[HighCard].Level = 3
	g.Draw = g.Draw[:35]
	g.Gone = make([]Card, 8)
	s := &g.State
	score := func() float64 { return s.NewEnv(3, 0).Score(s.Hand[:1], s.Hand[1:], nil, nil) }
	want(t, "unadjusted history", score(), 5460)
	stats := map[string]any{"original_size": float64(52), "current_size": float64(50)}
	matchLiveDeckSize(s, stats)
	want(t, "after Trading Card", score(), 6100)
	s.Gone = nil
	matchLiveDeckSize(s, stats)
	want(t, "resume without discarded cards", score(), 6100)
	stats["current_size"] = float64(53)
	matchLiveDeckSize(s, stats)
	want(t, "larger than initial deck", score(), 4820)
}
