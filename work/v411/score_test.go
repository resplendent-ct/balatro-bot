package main

import (
	"math"
	"testing"
)

func cs(t string) (out []Card) { // "KH TD*glass"
	i := 0
	for i < len(t) {
		if t[i] == ' ' {
			i++
			continue
		}
		c := Card{}
		for r := 2; r <= 14; r++ {
			if rankChars[r] == t[i] {
				c.Rank = uint8(r)
			}
		}
		for s := 0; s < 4; s++ {
			if suitChars[s] == t[i+1] {
				c.Suit = Suit(s)
			}
		}
		i += 2
		out = append(out, c)
	}
	return
}

func envWith(js ...JokerKind) (*State, func() *Env) {
	s := &State{Slots: 5, StartDeck: 52, Mouth: -1}
	for i := range s.Hands {
		s.Hands[i].Level = 1
	}
	for _, k := range js {
		s.Jokers = append(s.Jokers, newJoker(k))
	}
	return s, func() *Env { return s.NewEnv(3, 3) }
}

func want(t *testing.T, name string, got, exp float64) {
	t.Helper()
	if math.Abs(got-exp) > 1e-6*math.Max(1, exp) {
		t.Errorf("%s: got %v want %v", name, got, exp)
	}
}

func TestHandTypes(t *testing.T) {
	none := handFlags{}
	ff := handFlags{four: true}
	sc := handFlags{shortcut: true}
	sm := handFlags{smeared: true}
	for _, c := range []struct {
		cards string
		fl    handFlags
		ht    HandType
		mask  uint8
	}{
		{"KH", none, HighCard, 1}, {"2S KH 9D", none, HighCard, 2}, {"7H 7D 3S 2H", none, Pair, 3},
		{"7H 7D 3S 3H KD", none, TwoPair, 15}, {"7H 7D 7S 3H 3D", none, FullHouse, 31}, {"7H 7D 7S 2H 3D", none, Trips, 7},
		{"AH 2D 3S 4H 5D", none, Straight, 31}, {"TH JD QS KH AD", none, Straight, 31}, {"QH KD AS 2H 3D", none, HighCard, 4},
		{"2H 5H 9H JH KH", none, Flush, 31}, {"9H 9H 9H 9H KD", none, Quads, 15}, {"9H 9H 9H 9H KH", none, Quads, 15},
		{"9H 9H 9H 9H 9D", none, FiveKind, 31}, {"9H 9H 9H 9H 9H", none, FlushFive, 31}, {"9H 9H 9H KH KH", none, FlushHouse, 31},
		{"5H 6H 7H 8H 9H", none, StraightFlush, 31},
		{"9H 6H 5C 4H 3H", ff, StraightFlush, 31}, // published Four Fingers example
		{"2H 4D 6S 8H TD", sc, Straight, 31}, {"2H 4D 6S 8H JD", sc, HighCard, 16}, {"2H 5D 9H JD KH", sm, Flush, 31},
		{"TH JD QS KH 2D", ff, Straight, 15}, {"2S 5S 9S JS KH", ff, Flush, 15}, {"AH 2D 4S 5H 7D", sc, Straight, 31},
	} {
		ht, _, m := classify(cs(c.cards), c.fl)
		if ht != c.ht || m != c.mask {
			t.Errorf("%s: got %s mask %b, want %s mask %b", c.cards, handNames[ht], m, handNames[c.ht], c.mask)
		}
	}
}

func TestBaseScores(t *testing.T) {
	_, e := envWith()
	want(t, "ace high", e().Score(cs("AS"), nil, nil, nil), 16)
	want(t, "pair of aces", e().Score(cs("AS AH"), nil, nil, nil), (10+22)*2)
	want(t, "royal flush", e().Score(cs("TS JS QS KS AS"), nil, nil, nil), (100+51)*8)
	want(t, "quad aces", e().Score(cs("AS AH AC AD"), nil, nil, nil), (60+44)*7)
	want(t, "flush", e().Score(cs("2H 5H 9H JH KH"), nil, nil, nil), (35+36)*4)
	s, e2 := envWith()
	s.Hands[Flush].Level = 5
	want(t, "flush level 5", e2().Score(cs("2H 5H 9H JH KH"), nil, nil, nil), (95+36)*12)
	// The Arm drops level 5 to 4: 80 x 10 base (published example)
	s.Blind, s.Boss = 2, BArm
	want(t, "The Arm", e2().Score(cs("2H 5H 9H JH KH"), nil, nil, nil), (80+36)*10)
	// The Flint: 7 base Mult becomes 4 (published example); 60 chips become 30
	s.Boss = BFlint
	want(t, "The Flint", e2().Score(cs("AS AH AC AD"), nil, nil, nil), (30+44)*4)
}

func TestCardOrder(t *testing.T) {
	_, e := envWith()
	a, b := cs("TS")[0], cs("TH")[0]
	a.Enh, b.Enh = EMult, EGlass
	want(t, "mult then glass", e().Score([]Card{a, b}, nil, nil, nil), 30*(2+4)*2)
	want(t, "glass then mult", e().Score([]Card{b, a}, nil, nil, nil), 30*(2*2+4))
}

func TestJokers(t *testing.T) {
	_, e := envWith(JSquare)
	want(t, "Square grows first", e().Score(cs("KS KH KC KD"), nil, nil, nil), (60+40+4)*7)
	// Published example: glass red-seal King of Hearts, Sock and Buskin, three Bloodstones worth, all rolls hit
	s, e2 := envWith(JBrainstorm, JBlueprint, JBloodstone, JSockAndBuskin, JOops)
	s.Jokers = []Joker{newJoker(JBloodstone), newJoker(JBrainstorm), newJoker(JSockAndBuskin), newJoker(JOops)}
	s.Jokers = append([]Joker{newJoker(JBloodstone), newJoker(JBrainstorm), newJoker(JBrainstorm)}, s.Jokers[2:]...)
	k := cs("KH")
	k[0].Enh, k[0].Seal = EGlass, SRed
	want(t, "triple bloodstone", e2().Score(k, nil, nil, nil), math.Floor(35*math.Pow(1.5*1.5*1.5*2, 3)))
	// Blueprint copies to the right, Brainstorm the leftmost
	_, e3 := envWith(JBlueprint, JJoker, JBrainstorm)
	want(t, "copies: Brainstorm->Blueprint->Joker", e3().Score(cs("AS"), nil, nil, nil), 16*13)
	_, e4 := envWith(JBlueprint, JBrainstorm)
	want(t, "copy loop does nothing", e4().Score(cs("AS"), nil, nil, nil), 16)
	// order of +Mult and XMult
	_, e5 := envWith(JJoker, JCavendish)
	want(t, "+4 then x3", e5().Score(cs("AS"), nil, nil, nil), 16*15)
	_, e6 := envWith(JCavendish, JJoker)
	want(t, "x3 then +4", e6().Score(cs("AS"), nil, nil, nil), 16*7)
	// held cards
	_, e7 := envWith(JBaron, JMime)
	want(t, "Baron+Mime", e7().Score(cs("AS"), cs("KS KH 2D"), nil, nil), math.Floor(16*math.Pow(1.5, 4)))
	_, e8 := envWith(JRaisedFist)
	want(t, "Raised Fist", e8().Score(cs("AS"), cs("KS 3H 9D"), nil, nil), 16*7)
	_, e9 := envWith(JBlackboard)
	want(t, "Blackboard", e9().Score(cs("AH"), cs("KS 3C"), nil, nil), 16*3)
	want(t, "Blackboard off", e9().Score(cs("AH"), cs("KS 3H"), nil, nil), 16)
	// Hanging Chad + Photograph on a pair of kings: first king scores three times
	_, ea := envWith(JPhotograph, JHangingChad)
	want(t, "Photograph+Chad", ea().Score(cs("KH KS"), nil, nil, nil), (10+40)*2*8)
	// Full House contains a Pair, Two Pair and Three of a Kind
	_, eb := envWith(JJolly, JMad, JZany)
	want(t, "Full House contains", eb().Score(cs("7H 7D 7S 3H 3D"), nil, nil, nil), (40+27)*(4+8+10+12))
	// Baseball Card counts uncommon Jokers
	_, ec := envWith(JBaseball, JFibonacci, JHack)
	want(t, "Baseball", ec().Score(cs("KS"), nil, nil, nil), math.Floor(15*2.25))
	// Vampire: hand type is fixed before enhancements go
	_, ed := envWith(JVampire)
	v := cs("7H 6S 5H 4H 3H")
	v[1].Enh = EWild
	want(t, "Vampire on a wild straight flush", ed().Score(v, nil, nil, nil), math.Floor((100+25)*8*1.1))
	// Hiker pays the next trigger
	_, ee := envWith(JHiker, JHangingChad)
	want(t, "Hiker+Chad", ee().Score(cs("AS"), nil, nil, nil), 5+11+16+21)
	s2, ef := envWith()
	s2.Deck = DPlasma
	want(t, "Plasma", ef().Score(cs("AS AH"), nil, nil, nil), 17*17)
	_, eg := envWith(JFlowerPot)
	want(t, "Flower Pot", eg().Score(cs("7H 7D 7S 7C"), nil, nil, nil), (60+28)*7*3)
	_, eh := envWith(JStencil)
	want(t, "Stencil", eh().Score(cs("AS"), nil, nil, nil), 16*5)
	s3, ei := envWith(JSupernova, JCardSharp)
	s3.Hands[HighCard].Played, s3.Hands[HighCard].PlayedRound = 4, 1
	want(t, "Supernova+Card Sharp", ei().Score(cs("AS"), nil, nil, nil), 16*(1+5)*3)
}

// The expected score must equal the average of many rolled scores.
func TestExpectedMatchesRolls(t *testing.T) {
	r := NewRNG(5)
	for trial := 0; trial < 25; trial++ {
		g := NewSim(uint64(trial), DRed, 0)
		for i := 0; i < 5; i++ {
			g.Jokers = append(g.Jokers, newJoker(JokerKind(1+r.N(int(NumJ)-1))))
		}
		g.Jokers[0] = newJoker([]JokerKind{JMisprint, JBloodstone, JSpace, JOops}[trial%4])
		for i := range g.Jokers { // counters that react to luck make the average differ by design
			if g.Jokers[i].Kind == JLuckyCat || g.Jokers[i].Kind == JBull || g.Jokers[i].Kind == JBootstraps {
				g.Jokers[i] = newJoker(JJoker)
			}
		}
		var h []Card
		for i := 0; i < 8; i++ {
			h = append(h, g.rollCard(0.7, 0.4, 2))
		}
		e := g.NewEnv(r.N(3), r.N(3))
		exp := e.Score(h[:5], h[5:], nil, nil)
		sum, n := 0.0, 60000
		for i := 0; i < n; i++ {
			sum += e.Score(h[:5], h[5:], r, nil)
		}
		if avg := sum / float64(n); math.Abs(avg-exp) > 0.03*exp+1 {
			t.Errorf("trial %d %s: expected %v, average %v", trial, g.jokerText(), exp, avg)
		}
	}
}

func TestAnteTable(t *testing.T) {
	for _, c := range [][3]float64{{9, 0, 110000}, {10, 0, 560000}, {11, 0, 7200000}, {12, 0, 3e8}, {13, 0, 4.7e10}, {9, 2, 230000}, {9, 5, 460000}, {12, 5, 1.2e9}} {
		want(t, "ante", anteChips(int(c[0]), int(c[1])), c[2])
	}
}

// randomBot presses random legal buttons; the run must keep its books straight.
type randomBot struct{ r *RNG }

func (b *randomBot) Name() string { return "random" }
func (b *randomBot) Act(s *State) Action {
	sub := func(n, lo, hi int) []int {
		k := lo + b.r.N(hi-lo+1)
		if k > n {
			k = n
		}
		var out []int
		for i := range s.Hand {
			if s.Hand[i].Forced {
				out = append(out, i)
			}
		}
		for len(out) < k {
			c := b.r.N(n)
			dup := false
			for _, o := range out {
				dup = dup || o == c
			}
			if !dup {
				out = append(out, c)
			}
		}
		return out
	}
	if len(s.Cons) > 0 && b.r.P(0.5) && s.Phase != PhBlind {
		i := b.r.N(len(s.Cons))
		k := s.Cons[i].Kind
		var t []int
		if c, ok := cTargets[k]; ok && len(s.Hand) >= 3 {
			t = sub(len(s.Hand), c[0], c[1])
		}
		if s.CanUse(k, t) {
			return Action{Kind: AUse, Idx: i, Cards: t}
		}
	}
	switch s.Phase {
	case PhBlind:
		if s.Blind < 2 && b.r.P(0.3) {
			return Action{Kind: ASkipBlind}
		}
		return Action{Kind: ASelect}
	case PhHand:
		k := APlay
		if s.DiscLeft > 0 && b.r.P(0.5) {
			k = ADiscard
		}
		return Action{Kind: k, Cards: sub(len(s.Hand), 1, 5)}
	case PhPack:
		for i, it := range s.PackItems {
			var t []int
			if c, ok := cTargets[it.Cons]; it.Kind == ItCons && ok && len(s.Hand) >= 3 {
				t = sub(len(s.Hand), c[0], c[1])
			}
			if it.Kind == ItCard || (it.Kind == ItJoker && s.usedJ() < s.Slots) || (it.Kind == ItCons && s.CanUse(it.Cons, t)) {
				return Action{Kind: APick, Idx: i, Cards: t}
			}
		}
		return Action{Kind: ASkipPack}
	}
	if len(s.Jokers) > 3 && b.r.P(0.2) {
		return Action{Kind: ASellJoker, Idx: b.r.N(len(s.Jokers))}
	}
	for i, it := range s.Shop {
		if it.Cost <= s.Money && ((it.Kind == ItJoker && s.usedJ() < s.Slots) || (it.Kind == ItCons && s.usedC() < s.CSlots) || it.Kind == ItCard) {
			return Action{Kind: ABuy, Idx: i}
		}
	}
	for i := range s.ShopV {
		if s.Money >= 10 {
			return Action{Kind: ABuyVoucher, Idx: i}
		}
	}
	for i, p := range s.Packs {
		if !p.Sold && p.Cost <= s.Money {
			return Action{Kind: ABuyPack, Idx: i}
		}
	}
	return Action{Kind: ANextRound}
}

func TestFuzz(t *testing.T) {
	r := NewRNG(9)
	for i := 0; i < 3000; i++ {
		b := &randomBot{r}
		g := NewSim(uint64(i), Deck(i%int(NumDeck)), i%8)
		if i%3 == 0 { // get deeper by cheating the score, to reach every boss
			g.Endless = true
		}
		for g.Phase != PhOver && g.Stats.Actions < 1500 {
			if i%3 == 0 && g.Phase == PhHand {
				g.Need = 1
			}
			if g.Phase == PhCash {
				g.Do(Action{Kind: ACashOut})
				continue
			}
			g.Do(b.Act(&g.State))
			seen := map[int32]bool{}
			for _, c := range g.fullDeck() {
				if seen[c.ID] || c.Rank < 2 || c.Rank > 14 {
					t.Fatalf("run %d: card %v id %d duplicated or broken", i, c, c.ID)
				}
				seen[c.ID] = true
			}
			if g.usedC() > g.CSlots+1 || math.IsNaN(g.Chips) {
				t.Fatalf("run %d: state broken", i)
			}
		}
	}
}
