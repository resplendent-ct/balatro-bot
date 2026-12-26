package main

import (
	"math"
	"net/http/httptest"
	"testing"
)

// Reading the simulated game over the wire must give back the same state.
func TestStateRoundTrip(t *testing.T) {
	r := NewRNG(4)
	checked, fixed := 0, 0
	for i := 0; i < 100; i++ {
		b := &randomBot{r}
		m := &mock{seed: uint64(i)}
		m.g = NewSim(uint64(i), Deck(i%int(NumDeck)), i%8)
		m.g.Endless = true
		srv := httptest.NewServer(m)
		c := &client{url: srv.URL}
		tr := newTracker()
		for m.g.Phase != PhOver && m.g.Stats.Actions < 150 {
			g := &m.g.State
			raw, err := c.call("gamestate", nil)
			if err != nil {
				t.Fatal(err)
			}
			s, _ := tr.parseState(obj(raw))
			if s.Phase != g.Phase || s.Ante != g.Ante || s.Blind != g.Blind || s.Money != g.Money || s.Slots != g.Slots || s.CSlots != g.CSlots || s.Boss != g.Boss {
				t.Fatalf("run %d: basics differ: %+v / %+v", i, s, g)
			}
			if s.HandsMax != g.HandsMax || s.DiscMax != g.DiscMax || s.HandSize != g.HandSize+g.HandSizeRound {
				t.Fatalf("run %d deck %d: limits differ: %d %d %d / %d %d %d", i, g.Deck, s.HandsMax, s.DiscMax, s.HandSize, g.HandsMax, g.DiscMax, g.HandSize)
			}
			if g.Phase == PhHand {
				g.Need = 1 + g.Need*r.F()*0.2
				if len(s.Hand) != len(g.Hand) || len(s.Draw) != len(g.Draw) {
					t.Fatalf("run %d: card counts differ: %d %d %d / %d %d %d", i, len(s.Hand), len(s.Draw), len(s.Gone), len(g.Hand), len(g.Draw), len(g.Gone))
				}
				if len(s.Gone) != len(g.Gone) { // a card was destroyed this round, which the game does not report
					s.Gone = append([]Card(nil), g.Gone...)
					fixed++
				}
				n := min(5, len(g.Hand))
				a := g.NewEnv(1, 1).Score(g.Hand[:n], g.Hand[n:], nil, nil)
				b := s.NewEnv(1, 1).Score(s.Hand[:n], s.Hand[n:], nil, nil)
				if math.Abs(a-b) > 0.002*a+1 {
					t.Fatalf("run %d: score differs: sim %v, over the wire %v\n%s\n%s", i, a, b, g.jokerText(), s.jokerText())
				}
				checked++
			}
			if g.Phase == PhCash {
				m.g.Do(Action{Kind: ACashOut})
				continue
			}
			a := b.Act(g)
			if m.g.Do(a) == nil && (a.Kind == APlay || a.Kind == AUse && a.Idx < len(s.Cons) || a.Kind == ASellJoker || a.Kind == ASkipBlind) {
				tr.note(s, a)
			}
		}
		srv.Close()
	}
	t.Logf("%d hands compared, %d after a mid-round card loss", checked, fixed)
}

// Whole runs through the wire, with refusals thrown in, must finish.
func TestLiveRuns(t *testing.T) {
	skipWait = 0
	p := DefaultParams()
	p.Roll1, p.Roll2, p.Roll3, p.Deals, p.Pool = 3, 4, 4, 4, 4
	for i := 0; i < 12; i++ {
		m := &mock{seed: uint64(i) * 10}
		if i%3 == 2 {
			m.odd = 17
		}
		srv := httptest.NewServer(m)
		c := &client{url: srv.URL}
		c.call("menu", nil)
		raw, err := c.call("start", map[string]any{"deck": deckNames[i%15], "stake": stakeNames[i%8]})
		if err != nil {
			t.Fatal(err)
		}
		log := &scoreLog{}
		s, err := playLive(c, raw, 1, liveOpts{quiet: true, log: log, params: p})
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		if log.off > 0 {
			t.Errorf("run %d: %d scores off, %d exact", i, log.off, log.exact)
		}
		t.Logf("run %d: ante %d won %v scores %d exact %d lucky", i, s.Ante, s.Won, log.exact, log.random)
		srv.Close()
	}
}
