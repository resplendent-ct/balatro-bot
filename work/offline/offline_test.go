package main

import "testing"

func TestOnlyPublicKnownOpeningTags(t *testing.T) {
	good := map[Tag]bool{TagInvestment: true, TagFoil: true, TagHolo: true, TagCoupon: true}
	visible := map[Tag]bool{TagInvestment: true, TagFoil: true, TagHolo: true, TagCoupon: true,
		TagUncommon: true, TagRare: true, TagPoly: true, TagBoss: true, TagVoucher: true,
		TagCharm: true, TagDouble: true, TagJuggle: true, TagD6: true, TagSpeed: true, TagEconomy: true}
	for a := 0; a <= int(NumTag)+1; a++ {
		for b := 0; b <= int(NumTag)+1; b++ {
			for i := -1; i <= 4; i++ {
				want := visible[Tag(a)] && visible[Tag(b)] && !good[Tag(a)] && Tag(b) != TagInvestment && i >= 0 && i < 3
				if retryOpening(Tag(a), Tag(b), i) != want {
					t.Fatalf("%d %d %d", a, b, i)
				}
			}
		}
	}
}

func TestRerollStopsAndKeepsChoice(t *testing.T) {
	count := [4]int{}
	for i := uint64(40000); i < 40400; i += 4 {
		for _, screen := range []bool{false, true} {
			d := Deck((i / 4) % uint64(NumDeck))
			s := int((i / 4) % 8)
			g, r := opening(i, d, s, screen)
			if g.Deck != d || g.Stake != s || g.Ante != 1 || g.Round != 0 || g.Phase != PhBlind || g.Stats.Actions != 0 {
				t.Fatal("start changed")
			}
			if !screen && r.Retries != 0 || r.Seed != i+uint64(r.Retries) || len(r.Tags) != r.Retries+1 {
				t.Fatal(r)
			}
			if screen {
				count[r.Retries]++
			}
			for k, p := range r.Tags {
				if (screen && retryOpening(p[0], p[1], k)) != (k < r.Retries) {
					t.Fatal(r)
				}
			}
		}
	}
	for _, n := range count {
		if n == 0 {
			t.Fatal(count)
		}
	}
}

func TestSameUntilClearThenEndless(t *testing.T) {
	// Check paths against the unmodified simulator with the same public state.
	p := playSettings()
	for _, tc := range []struct {
		seed uint64
		d    Deck
		s    int
	}{{52910101, DCheckered, 0}, {68700000, DCheckered, 7}} {
		before := Run(NewSearchBot(p, tc.seed), tc.seed, tc.d, tc.s, nil)
		g, res := opening(tc.seed, tc.d, tc.s, false)
		if err := automatic(g, &res, NewSearchBot(p, tc.seed), nil); err != nil {
			t.Fatal(err)
		}
		if before.Won != res.Won || res.Refusals != 0 || g.Phase != PhOver {
			t.Fatal(res)
		}
		if before.Won {
			if res.AtClear != before.Stats.Actions || res.PeakAnte < 9 || res.Actions <= res.AtClear || !g.Endless {
				t.Fatal(before.Stats.Actions, res)
			}
		} else if res.AtClear != 0 || before.Ante != res.Ante || before.Stats.Actions != res.Actions || before.Stats.Best != res.Best || g.Endless {
			t.Fatal(res)
		}
	}
}
