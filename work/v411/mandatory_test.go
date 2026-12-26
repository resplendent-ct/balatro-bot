package main

import (
	"math/bits"
	"slices"
	"testing"
)

func legalMarked(hand []Card, idx []int) bool {
	if len(idx) == 0 || len(idx) > 5 {
		return false
	}
	seen := map[int]bool{}
	for _, k := range idx {
		if k < 0 || k >= len(hand) || seen[k] {
			return false
		}
		seen[k] = true
	}
	for k, c := range hand {
		if c.Forced && !seen[k] {
			return false
		}
	}
	return true
}

func TestAllMarkedSubsets(t *testing.T) {
	hand := cs("AH 2S 3S 4H 5S 6H 7S 8S")
	total := 0
	for forced := 0; forced < 256; forced++ {
		if bits.OnesCount(uint(forced)) > 5 {
			continue
		}
		for k := range hand {
			hand[k].Forced = forced&(1<<k) != 0
		}
		for played := 1; played < 256; played++ {
			if bits.OnesCount(uint(played)) > 5 {
				continue
			}
			var idx []int
			for k := range hand {
				if played&(1<<k) != 0 {
					idx = append(idx, k)
				}
			}
			copyIdx := slices.Clone(idx)
			result := requireMarked(hand, idx)
			if !slices.Equal(idx, copyIdx) || !legalMarked(hand, result) {
				t.Fatal(forced, idx, result)
			}
			if legalMarked(hand, idx) && !slices.Equal(idx, result) {
				t.Fatal("changed valid selection")
			}
			total++
		}
	}
	t.Log("eight cards, all marked positions and candidate sets", total)
}

func TestBellCopyAndPending(t *testing.T) {
	g := ruleFixture()
	g.Blind, g.Boss = 2, BCerulean
	g.startRound()
	for k := range g.Hand {
		g.Hand[k].Forced = k == 7
	}
	if err := g.useCons(TDeath, []int{6, 7}); err != nil {
		t.Fatal(err)
	}
	if !g.Hand[6].Forced || !g.Hand[7].Forced {
		t.Fatal("copy fixture did not reproduce the problem")
	}
	b := NewSearchBot(DefaultParams(), 44)
	b.queue = []Action{{Kind: APlay, Cards: []int{1, 3, 4, 5, 7}}}
	if b.validContinuation(&g.State, b.queue[0]) || b.validContinuation(&g.State, Action{Kind: ADiscard, Cards: []int{6, 6, 7}}) {
		t.Fatal("accepted stale selection")
	}
	if !b.validContinuation(&g.State, Action{Kind: APlay, Cards: []int{7, 6}}) {
		t.Fatal("rejected legal selection")
	}
	e := g.NewEnv(g.HandsLeft-1, g.DiscLeft)
	plays := b.allPlays(&g.State, e)
	opts := b.options(&g.State, e, plays, 7)
	if len(plays) == 0 || len(opts) == 0 {
		t.Fatal("no legal choices")
	}
	for _, o := range append(plays, opts...) {
		if !legalMarked(g.Hand, o.cards) {
			t.Fatal(o)
		}
	}
	for _, c := range e.gen(g.Hand, nil) {
		var idx []int
		for _, k := range c.idx[:c.n] {
			idx = append(idx, int(k))
		}
		if !legalMarked(g.Hand, idx) {
			t.Fatal("invalid simulated selection", idx)
		}
	}
	a := b.Act(&g.State)
	if a.Kind != APlay && a.Kind != ADiscard || !legalMarked(g.Hand, a.Cards) {
		t.Fatal(a)
	}
	mustDo(t, g, a)
}

func TestBellThreeCopiesAndLargeHand(t *testing.T) {
	g := ruleFixture()
	g.Blind, g.Boss = 2, BCerulean
	g.startRound()
	for k := range g.Hand {
		g.Hand[k].Forced = k == 6
	}
	if err := g.useCons(XCryptid, []int{6}); err != nil {
		t.Fatal(err)
	}
	q := roller{e: *g.NewEnv(2, 1), hand: g.Hand}
	if ix := q.discardToward(1<<6 | 1<<8 | 1<<9); !legalMarked(g.Hand, ix) {
		t.Fatal("rollout did not discard all required cards", ix)
	}
	g.Hand = append(g.Hand, cs("2H 3H 4H 6H 7H 8H 2D 2C")...)
	g.Hand[17].Forced = true
	b := NewSearchBot(DefaultParams(), 111)
	candidates := b.allPlays(&g.State, &q.e)
	if len(candidates) == 0 {
		t.Fatal("pruned a required card")
	}
	for _, o := range candidates {
		if !legalMarked(g.Hand, o.cards) {
			t.Fatal(o.cards)
		}
	}
}

func TestBellRejectedPlayReplay(t *testing.T) {
	const seed = 54782496
	p := DefaultParams()
	p.Deals, p.Roll1, p.Roll2, p.Roll3 = 60, 16, 48, 120
	b := NewSearchBot(p, seed)
	g := NewSim(seed, DCheckered, 0)
	reached := false
	for g.Phase != PhOver && g.Stats.Actions < 20000 {
		a := Action{Kind: ACashOut}
		if g.Phase != PhCash {
			a = b.Act(&g.State)
		}
		if g.Phase == PhHand && (a.Kind == APlay || a.Kind == ADiscard) {
			count := 0
			for _, c := range g.Hand {
				if c.Forced {
					count++
				}
			}
			if count > 1 {
				reached = true
			}
			if !legalMarked(g.Hand, a.Cards) {
				t.Fatal("invalid selection", a)
			}
		}
		mustDo(t, g, a)
	}
	if !reached || !g.Won || g.Phase != PhOver {
		t.Fatal("did not replay Bell copy and pass ante eight")
	}
	t.Log("passed copied forced card and cleared", g.Stats.Actions, "actions, no refusal")
}
