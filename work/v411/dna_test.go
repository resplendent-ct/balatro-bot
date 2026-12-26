package main

import (
	"slices"
	"testing"
)

func TestDNARecordedOpeningScores(t *testing.T) {
	for _, tc := range []struct {
		card  string
		holo  float64
		prior int
		score float64
	}{{"AS", 1.25, 1, 156}, {"6C", 1.5, 2, 96}, {"9H", 2, 3, 323}, {"6S", 2.25, 6, 220}} {
		s, env := envWith(JSupernova, JDna, JCrafty, JPhotograph, JHologram)
		s.Hands[HighCard].Played = tc.prior
		s.Jokers[4].N = tc.holo
		p := cs(tc.card)
		var h []Card
		switch tc.card {
		case "AS":
			p[0].Enh = EGlass
			p[0].Seal = SBlue
			h = cs("AS JS 9H 5S 4C 4C 2C")
			h[2].Enh = ESteel
			h[2].Seal = SRed
		case "6C":
			p[0].Enh = EGlass
			h = cs("KS JS 9S 8H 7S 6H 4C")
			h[6].Enh = ELucky
			h[6].Seal = SPurple
		case "9H":
			p[0].Enh = ESteel
			p[0].Seal = SRed
			h = cs("AS AH QH 5S 4H 3S")
		case "6S":
			p[0].Enh = EGold
			h = cs("TS TH 9S 7H 4C 3H 2H 2C")
		}
		e := env()
		prev := slices.Clone(s.Jokers)
		saved := slices.Clone(h)
		var out Out
		for i := 0; i < 3; i++ {
			want(t, tc.card, e.previewPlay(p, h, nil, &out), tc.score)
		}
		if !slices.Equal(s.Jokers, prev) || !slices.Equal(e.js, prev) || !slices.Equal(saved, h) {
			t.Fatal("a preview changed its inputs")
		}
		want(t, "one Hologram increase", out.Js[4].N, tc.holo+.25)
		s.Hand = append(slices.Clone(p), h...)
		for i := range s.Hand {
			s.Hand[i].ID = int32(i + 1)
		}
		var log scoreLog
		log.check(s, Action{Kind: APlay, Cards: []int{0}}, 50, 50+tc.score, false)
		if log.exact != 1 {
			t.Fatalf("live comparison failed %v", log)
		}
	}
}
func TestDNAConditionsAndCopyTargets(t *testing.T) {
	s, env := envWith(JBlueprint, JDna, JHologram)
	p := cs("KH")
	p[0].Enh = ESteel
	h := cs("AC 2S")
	e := env()
	if e.dnaCopies(1) != 2 || e.dnaCopies(2) != 0 {
		t.Fatal("copy count")
	}
	var out Out
	e.previewPlay(p, h, nil, &out)
	want(t, "two copies", out.Js[2].N, 1.5)
	s.PlayedRound = 1
	e = env()
	want(t, "later hand unchanged", e.previewPlay(p, h, nil, nil), e.Score(p, h, nil, nil))
	s.PlayedRound = 0
	s.Jokers[1].Debuff = true
	if env().dnaCopies(1) != 0 {
		t.Fatal("copied disabled DNA")
	}
	s.Jokers[1].Debuff = false
	e = env()
	want(t, "not a single card", e.previewPlay(h, p, nil, nil), e.Score(h, p, nil, nil))
}
func TestDNARolloutMatchesIndependentSimulator(t *testing.T) {
	g := ruleFixture(JBlueprint, JDna, JHologram)
	mustDo(t, g, Action{Kind: ASelect})
	g.Need = 1e9
	g.Hand[0].Enh = ESteel
	g.Hand[0].Seal = SRed
	g.Hand[0].Rank = 9
	e := g.NewEnv(g.HandsLeft-1, g.DiscLeft)
	p, h := g.take([]int{0})
	var out Out
	score := e.previewPlay(p, h, nil, &out)
	q := roller{e: *e, hand: slices.Clone(g.Hand), draw: slices.Clone(g.Draw), hands: g.HandsLeft, disc: g.DiscLeft, size: g.curHandSize(), need: g.Need, rng: NewRNG(15)}
	q.dc = countCards(q.draw)
	q.e.js = out.Js
	q.applyPlay([]uint8{0}, score, e.dnaCopies(1))
	mustDo(t, g, Action{Kind: APlay, Cards: []int{0}})
	want(t, "DNA simulation", g.Chips, score)
	if len(q.hand) != len(g.Hand) || len(q.draw) != len(g.Draw) || q.e.first || q.e.dnaCopies(1) != 0 {
		t.Fatalf("copies and refill: simulated hand=%d draw=%d, expected hand=%d draw=%d", len(q.hand), len(q.draw), len(g.Hand), len(g.Draw))
	}
	want(t, "no repeat upgrade", q.e.js[2].N, g.Jokers[2].N)
	if q.e.steels != g.NewEnv(2, 2).steels {
		t.Fatal("steel total was not advanced")
	}
}
