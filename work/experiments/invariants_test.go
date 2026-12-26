package main

import (
	"slices"
	"testing"
)

// Run separate decision processes on precisely the same visible state. Hide
// draw order by reversing it on one side. Rotate cards among concealed slots,
// keeping positional restrictions and the set of concealed cards unchanged.
func TestIndependentPublicState(t *testing.T) {
	var games, actions, concealed, hands, shops, packs, blinds int
	for deck := Deck(0); deck < NumDeck; deck++ {
		for stake := range stakeNames {
			seed := uint64(94771100 + 53*int(deck) + stake)
			g := NewSim(seed, deck, stake)
			a := NewSearchBot(DefaultParams(), seed+937)
			b := NewSearchBot(DefaultParams(), seed+937)
			for g.Phase != PhOver {
				if g.Stats.Actions > 7500 {
					t.Fatalf("no progress in %s %s", deckNames[deck], stakeNames[stake])
				}
				if g.Phase == PhCash {
					if err := g.Do(Action{Kind: ACashOut}); err != nil {
						t.Fatal(err)
					}
					continue
				}
				switch g.Phase {
				case PhHand:
					hands++
				case PhShop:
					shops++
				case PhPack:
					packs++
				case PhBlind:
					blinds++
				}
				counter := g.State.clone()
				slices.Reverse(counter.Draw)
				var hidden []int
				for i, c := range counter.Hand {
					if c.Down {
						hidden = append(hidden, i)
					}
				}
				if len(hidden) > 1 {
					concealed++
					for i := 1; i < len(hidden); i++ {
						f, l := hidden[i-1], hidden[i]
						p, q := counter.Hand[f].Forced, counter.Hand[l].Forced
						counter.Hand[f], counter.Hand[l] = counter.Hand[l], counter.Hand[f]
						counter.Hand[f].Forced, counter.Hand[l].Forced = p, q
					}
				}
				left, right := a.Act(&g.State), b.Act(counter)
				if left.Kind != right.Kind || left.Idx != right.Idx || !slices.Equal(left.Cards, right.Cards) {
					t.Fatalf("changed action %s %s seed=%d ante=%d action=%d phase=%d hidden=%d %v <> %v", deckNames[deck], stakeNames[stake], seed, g.Ante, g.Stats.Actions, g.Phase, len(hidden), left, right)
				}
				if err := g.Do(left); err != nil {
					t.Fatalf("%s %s seed=%d ante=%d action=%d phase=%d %v invalid: %v", deckNames[deck], stakeNames[stake], seed, g.Ante, g.Stats.Actions, g.Phase, left, err)
				}
				actions++
			}
			games++
		}
		t.Logf("%s covered all %d stakes. %d decisions so far", deckNames[deck], len(stakeNames), actions)
	}
	if games != 120 || hands == 0 || concealed == 0 || packs == 0 || blinds == 0 || shops == 0 {
		t.Fatal("missing coverage")
	}
	t.Logf("matched %d decisions in %d games including %d hand, %d shop, %d pack, %d blind, %d with at least two concealed cards", actions, games, hands, shops, packs, blinds, concealed)
}

// An earlier V3 game sold a $1 Credit Card at -$2 to buy a
// $2 Splash. It is impossible once the $20 facility has disappeared.
func TestCreditSaleRecheck(t *testing.T) {
	g := ruleFixture(JCreditCard)
	g.Phase = PhShop
	g.Ante = 8
	g.Slots = 1
	g.Money = -2
	g.Jokers[0].Cost = 2
	g.Shop = []Item{{Kind: ItJoker, Joker: newJoker(JSplash), Cost: 2}}
	if g.Jokers[0].SellValue() != 1 || g.debtFloor() != -20 || afterSaleFloor(&g.State, 0) != 0 {
		t.Fatal("incorrect pre- or post-sale credit allowance")
	}
	b := NewSearchBot(DefaultParams(), 7)
	m := b.startMarket(&g.State)
	gain, sale := m.joker(g.Shop[0].Joker, g.Shop[0].Cost)
	if sale >= 0 || gain >= 0 {
		t.Fatalf("illegal sale was proposed: gain=%f sale=%d", gain, sale)
	}
	a := Action{Kind: ABuy, Idx: 0}
	mustDo(t, g, Action{Kind: ASellJoker, Idx: 0})
	if g.Money != -1 || b.validContinuation(&g.State, a) {
		t.Fatal("queued an unfunded replacement")
	}
	if g.Do(a) == nil {
		t.Fatal("simulator unexpectedly accepted unaffordable purchase")
	}
	g.Money = 2
	if !b.validContinuation(&g.State, a) {
		t.Fatal("blocked an exactly funded purchase")
	}
	mustDo(t, g, a)
	if g.Money != 0 || g.Jokers[0].Kind != JSplash {
		t.Fatal("wrong final balance")
	}
	g = ruleFixture(JCreditCard, JCreditCard)
	if afterSaleFloor(&g.State, 1) != -20 {
		t.Fatal("remaining credit lost on sale")
	}
}
