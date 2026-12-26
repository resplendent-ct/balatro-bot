package main

// A bounded integration fixture. Only serve a synthetic simulator on loopback.
import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"
)

func TestFullSessionFixture(t *testing.T) {
	p := os.Getenv("AUTO_FIXTURE_DIR")
	if p == "" {
		t.Skip()
	}
	type dict = map[string]any
	m := &mock{g: NewSim(1, DCheckered, 0), seed: 1}
	var serial, retries, games int
	serial = 1
	menu := true
	var lock sync.Mutex
	var tags = [NumTag]string{"", "tag_uncommon", "tag_rare", "tag_negative", "tag_foil", "tag_holo", "tag_polychrome", "tag_investment", "tag_voucher", "tag_boss", "tag_standard", "tag_charm", "tag_meteor", "tag_buffoon", "tag_handy", "tag_garbage", "tag_ethereal", "tag_coupon", "tag_double", "tag_juggle", "tag_d_six", "tag_top_up", "tag_skip", "tag_orbital", "tag_economy"}
	start := func(seed uint64) {
		serial++
		menu = false
		m.g, m.seed = NewSim(seed, DCheckered, 0), seed
		m.g.Endless = true
	}
	handler := func(w http.ResponseWriter, r *http.Request) {
		lock.Lock()
		defer lock.Unlock()
		var q dict
		if json.NewDecoder(r.Body).Decode(&q) != nil {
			w.WriteHeader(400)
			return
		}
		method := str(q["method"])
		params := obj(q["params"])
		out := dict{"id": q["id"], "jsonrpc": "2.0"}
		ticket := fmt.Sprintf("run-%d", serial)
		if method == "auto_advance" {
			if str(params["ticket"]) != ticket || str(params["token"]) != "mock" {
				w.WriteHeader(403)
				return
			}
			ok := false
			switch str(params["op"]) {
			case "new":
				if menu && games < 2 {
					retries = 0
					start(uint64(52910100 + 4*games))
					ok = true
				}
			case "retry":
				if !menu && m.g.Stats.Actions == 0 && retries < 3 {
					retries++
					start(m.seed + 1)
					ok = true
				}
			case "menu":
				if m.g.Phase == PhOver && !menu {
					serial++
					menu = true
					games++
					ok = true
				}
			}
			out["result"] = dict{"accepted": ok}
		} else if method == "start" || method == "menu" || (menu && method != "gamestate") {
			w.WriteHeader(403)
			return
		} else {
			res, e := m.do(method, params)
			if e != nil {
				out["error"] = dict{"code": e.Code, "message": e.Message, "data": dict{"name": e.Name}}
			} else {
				g := obj(res)
				stats := dict{"run_no": serial, "skips": m.g.Skips}
				g["bot_stats"] = stats
				if menu {
					g["state"] = "MENU"
					stats["auto"] = dict{"ticket": ticket, "op": "new", "deck": "CHECKERED", "stake": "WHITE"}
				} else if m.g.Phase == PhOver {
					stats["auto"] = dict{"ticket": ticket, "op": "menu"}
					stats["paused"] = true
				} else if m.g.Stats.Actions == 0 {
					stats["opening"] = dict{"ticket": ticket, "op": "retry", "small": tags[m.g.Tags[0]], "big": tags[m.g.Tags[1]], "retries": retries}
				}
				out["result"] = g
			}
		}
		json.NewEncoder(w).Encode(out)
	}
	s := httptest.NewServer(http.HandlerFunc(handler))
	defer s.Close()
	if err := os.WriteFile(p+"/url", []byte(s.URL), 0600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(p + "/done"); err == nil {
			return
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatal("no finish signal")
}
