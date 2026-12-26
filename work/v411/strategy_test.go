package main

import (
	"math"
	"reflect"
	"testing"
)

func ruleFixture(kinds ...JokerKind) *Sim {
	g := NewSim(2479, DRed, 0)
	g.Tags = [2]Tag{}
	for _, k := range kinds {
		j := newJoker(k)
		j.ID = g.id()
		g.Jokers = append(g.Jokers, j)
	}
	return g
}
func mustDo(t *testing.T, g *Sim, a Action) {
	t.Helper()
	if err := g.Do(a); err != nil {
		t.Fatalf("action %+v failed: %v", a, err)
	}
}

func TestCopyAtBlind(t *testing.T) {
	g := ruleFixture(JCavendish, JBlueprint, JBurglar, JBrainstorm, JCeremonial)
	b := NewSearchBot(DefaultParams(), 1)
	before := g.roundHands()
	a := b.Act(&g.State)
	if a.Kind != AOrder {
		t.Fatalf("expected order, got %+v", a)
	}
	mustDo(t, g, a)
	if g.Jokers[len(g.Jokers)-1].Kind != JCeremonial {
		t.Fatal("the dagger would eat an ally")
	}
	a = b.Act(&g.State)
	if a.Kind != ASelect {
		t.Fatalf("expected select, got %+v", a)
	}
	mustDo(t, g, a)
	if g.HandsLeft != before+9 || g.DiscLeft != 0 || len(g.Jokers) != 5 {
		t.Fatalf("hands %d, discards %d, jokers %v", g.HandsLeft, g.DiscLeft, g.Jokers)
	}
	a = b.Act(&g.State)
	if a.Kind != AOrder {
		t.Fatalf("expected to return to scoring order, got %+v", a)
	}
	mustDo(t, g, a)
	n := 0
	for _, k := range g.effKinds() {
		if k == JCavendish {
			n++
		}
	}
	if n != 3 {
		t.Fatal("copies did not return to scoring")
	}
}

func TestDiscardAbilities(t *testing.T) {
	g := ruleFixture(JCavendish, JBlueprint, JBurnt, JBrainstorm)
	mustDo(t, g, Action{Kind: ASelect})
	g.Hand = cs("AH AS 4D QC 7C 8D 9S TH")
	a := Action{Kind: ADiscard, Cards: []int{0, 1}}
	o, ok := g.rewardOrder(a)
	if !ok {
		t.Fatal("missing copy order")
	}
	mustDo(t, g, Action{Kind: AOrder, Cards: o})
	l := g.Hands[Pair].Level
	mustDo(t, g, a)
	if g.Hands[Pair].Level != l+3 {
		t.Fatalf("pair level %d", g.Hands[Pair].Level)
	}
	if _, ok := g.rewardOrder(a); ok {
		t.Fatal("Burnt works only on first discard")
	}
}
func TestAvoidCopyCycles(t *testing.T) {
	g := ruleFixture(JBlueprint, JBlueprint, JBrainstorm, JMail, JBlueprint, JBrainstorm)
	g.Jokers[0].Debuff = true
	g.Jokers[3].T = 14
	g.Hand = cs("AH 2S")
	o, ok := g.rewardOrder(Action{Kind: ADiscard, Cards: []int{0}})
	if !ok {
		t.Fatal("no order")
	}
	mustDo(t, g, Action{Kind: AOrder, Cards: o})
	count := 0
	for _, k := range g.effKinds() {
		if k == JMail {
			count++
		}
	}
	if count != 5 {
		t.Fatalf("expected 5 active mail effects, got %d", count)
	}
	if _, ok := g.rewardOrder(Action{Kind: ADiscard, Cards: []int{0}}); ok {
		t.Fatal("keeps reordering")
	}
	g.JHidden = true
	if _, ok := g.rewardOrder(Action{Kind: ADiscard, Cards: []int{0}}); ok {
		t.Fatal("attempted to reorder hidden jokers")
	}
}

func TestCashAffectsScore(t *testing.T) {
	for _, k := range []JokerKind{JBull, JBootstraps} {
		g := ruleFixture(k)
		g.Ante = 6
		g.Money = 30
		g.Phase = PhShop
		p := DefaultParams()
		p.Deals = 4
		b := NewSearchBot(p, 71)
		m := b.startMarket(&g.State)
		m.setBase()
		old := g.Money
		if d := m.spendScore(10); !(d > 0) {
			t.Fatalf("ignores cash for %v: %g", k, d)
		}
		if g.Money != old {
			t.Fatal("evaluation spent real money")
		}
		if k == JBootstraps && math.Abs(m.spendScore(0)) > 1e-8 {
			t.Fatal("free roll affected score")
		}
	}
}

func TestTradeRules(t *testing.T) {
	g := ruleFixture(JCampfire)
	g.Phase = PhShop
	g.addCons(handPlanet[Pair])
	g.addCons(handPlanet[FiveKind])
	g.Hands[Pair].Level = 6
	if g.fuel(handPlanet[Pair]) || g.fuel(THermit) || g.fuel(TJustice) || !g.fuel(handPlanet[FiveKind]) {
		t.Fatal("would sell a needed card")
	}
	g.Cons = g.Cons[1:]
	b := NewSearchBot(DefaultParams(), 2)
	a := b.Act(&g.State)
	v := g.Jokers[0].N
	if a.Kind != ASellCons {
		t.Fatalf("did not sell spare %v", a)
	}
	mustDo(t, g, a)
	if g.Jokers[0].N != v+.25 {
		t.Fatal("no campfire growth")
	}
}

func TestHiddenInventoryInvariant(t *testing.T) {
	g := ruleFixture()
	mustDo(t, g, Action{Kind: ASelect})
	g.Blind, g.Boss = 2, BFish
	g.Hand[0].Down = true
	g.Hand[1].Down = true
	a := publicInventory(&g.State)
	x := g.Hand[0]
	g.Hand[0], g.Draw[5] = g.Draw[5], x
	g.Hand[0].Down = true
	g.Draw[5].Down = false
	b := publicInventory(&g.State)
	if !reflect.DeepEqual(a.Hand, b.Hand) || !reflect.DeepEqual(a.Draw, b.Draw) {
		t.Fatal("hidden assignment can affect choice")
	}
	p := DefaultParams()
	p.Roll1, p.Roll2, p.Roll3 = 3, 6, 10
	for i := uint64(0); i < 6; i++ {
		f := NewSearchBot(p, i).Act(a)
		h := NewSearchBot(p, i).Act(b)
		if !reflect.DeepEqual(f, h) {
			t.Fatalf("hidden assignment used: %v / %v", f, h)
		}
	}
}

func TestHypergeometric(t *testing.T) {
	choose := func(n, k int) int {
		if k < 0 || k > n {
			return 0
		}
		z := 1
		for i := 1; i <= k; i++ {
			z = z * (n - i + 1) / i
		}
		return z
	}
	for N := 1; N <= 18; N++ {
		for n := 0; n <= N; n++ {
			for k := 0; k <= N; k++ {
				for m := 0; m <= min(k, n)+1; m++ {
					num := 0
					for r := m; r <= min(k, n); r++ {
						num += choose(k, r) * choose(N-k, n-r)
					}
					w := float64(num) / float64(choose(N, n))
					if v := atLeast(m, k, n, N); math.Abs(v-w) > 1e-10 {
						t.Fatalf("atLeast(%d,%d,%d,%d)=%g, want %g", m, k, n, N, v, w)
					}
				}
			}
		}
	}
}
func TestPsychicNeedsFiveCards(t *testing.T) {
	s, _ := envWith(JJolly)
	s.Blind, s.Boss = 2, BPsychic
	hand := cs("AS AH 9C 7S 5H 2C 3D 4S")
	e := s.NewEnv(2, 1)
	c, score := e.fastBest(hand, nil)
	if c.n != 5 || score <= 0 {
		t.Fatalf("no scoring play into Psychic: %v, %g", c, score)
	}
}

func TestNoRepeatedPhysicalCards(t *testing.T) {
	r := NewRNG(973)
	s, e := envWith()
	for trial := 0; trial < 2500; trial++ {
		s.Hand = nil
		for i, n := 0, 1+r.N(16); i < n; i++ {
			c := Card{Rank: uint8(2 + r.N(13)), Suit: Suit(r.N(4))}
			if r.N(4) == 0 || i == 0 {
				c.Enh = EStone
			} else if r.N(7) == 0 {
				c.Enh = EWild
			}
			s.Hand = append(s.Hand, c)
		}
		env := e()
		env.fl = handFlags{four: trial%2 == 0, shortcut: trial%3 == 0, smeared: trial%5 == 0}
		if trial%7 == 0 {
			env.boss = BPsychic
		}
		for _, pick := range env.gen(s.Hand, nil) {
			mask := uint32(0)
			if pick.n == 0 || pick.n > 5 {
				t.Fatal(pick)
			}
			for _, i := range pick.idx[:pick.n] {
				if int(i) >= len(s.Hand) || mask&(1<<i) != 0 {
					t.Fatalf("invalid physical card repeated in %v", pick)
				}
				mask |= 1 << i
			}
		}
		rf := stratRefs(trial % numStrat)
		ready, at := env.ready(s.Hand, &rf)
		ref, _ := stratBest(env, s.Hand, &rf)
		if at != ref {
			t.Fatalf("optimized deal chose %v, want %v", at, ref)
		}
		for _, p := range ready {
			if int(p.n)+len(p.held) != len(s.Hand) {
				t.Fatal("card count changed during scoring")
			}
		}
	}
}
func TestOpenEndedAndJointOdds(t *testing.T) {
	want(t, "two missing ranks", completeRanks([]int{2, 1}, 2, 5), 2./10)
	want(t, "three missing ranks", completeRanks([]int{1, 2, 2}, 3, 7), 4./35)
	hand := cs("7H 8S 9D TC 2S AS 3D KH")
	s, e := envWith()
	s.Hand = hand
	dc := countCards(cs("6H 6D JC JD 2H 2D 2C 4H 4D 4C"))
	r := refs{}
	r[Straight] = 100.
	for _, o := range e().plans(hand, &dc, 1, &r, nil) {
		if o.keep == 15 && o.kind == Straight {
			want(t, "both ends", o.val, 100*atLeast(1, 4, 4, 10))
			return
		}
	}
	t.Fatal("missing open-ended straight")
}

func TestHoldBlueOrGlassWhenPlayingOut(t *testing.T) {
	g := ruleFixture(JJoker)
	mustDo(t, g, Action{Kind: ASelect})
	g.Hand = cs("AH KH QH TH 8H 7H 4H 3H")
	g.Hand[0].Seal = SBlue
	g.Hand[1].Enh = EGlass
	g.Need = 180
	b := NewSearchBot(DefaultParams(), 18)
	g.DiscLeft = 0
	a := b.Act(&g.State)
	if a.Kind != APlay || contains(a.Cards, 0) || contains(a.Cards, 1) {
		t.Fatalf("unnecessary loss of a seal or glass %v", a)
	}
	mustDo(t, g, a)
	if g.Phase != PhCash || len(g.Cons) != 1 {
		t.Fatalf("expected a free planet %v", g.Cons)
	}
}

func TestNoUnspendableLastSkip(t *testing.T) {
	g := ruleFixture(JJoker)
	g.Ante, g.Blind, g.PlayedRun, g.Money = 8, 1, 57, 32
	b := NewSearchBot(DefaultParams(), 33)
	for _, tag := range []Tag{TagHandy, TagGarbage, TagEconomy, TagCoupon, TagRare, TagInvestment} {
		if b.worthSkipping(&g.State, tag) {
			t.Errorf("gave up last shop for %v", tag)
		}
	}
	if !b.worthSkipping(&g.State, TagBoss) {
		t.Fatal("a direct boss change can still matter")
	}
}

func TestDeathUsesRightCard(t *testing.T) {
	g := ruleFixture()
	mustDo(t, g, Action{Kind: ASelect})
	g.Hand = cs("AH 3D 7S 9C 5H 2D 4D TH")
	g.Hand[0].Enh = EGlass
	g.Hand[1].Seal = SBlue
	g.Hand[2].Seal = SPurple
	g.Hand[6].Seal = SBlue
	g.Hand[6].Enh = EGold
	g.addCons(TDeath)
	b := NewSearchBot(DefaultParams(), 2)
	idx, ok := b.targetsFor(&g.State, TDeath)
	if !ok || len(idx) != 2 || idx[0] <= 2 || idx[1] != 6 || idx[0] >= idx[1] {
		t.Fatalf("unsafe Death targets %v", idx)
	}
	mustDo(t, g, Action{Kind: AUse, Cards: idx, Idx: 0})
	if g.Hand[idx[0]].Seal != SBlue || g.Hand[idx[0]].Enh != EGold {
		t.Fatal("did not duplicate the chosen card")
	}
}

func TestGlassTrigger(t *testing.T) {
	g := ruleFixture(JHangingChad)
	mustDo(t, g, Action{Kind: ASelect})
	g.Hand = cs("KS KC 9D 8H 5D 3C 2S 7H")
	g.HandsLeft = 1
	g.Need = 280
	b := NewSearchBot(DefaultParams(), 76)
	idx, ok := b.glassNow(&g.State)
	if !ok || len(idx) != 1 || idx[0] > 1 {
		t.Fatalf("missed a scoring pair %v", idx)
	}
	g.Need = 25
	if _, ok := b.glassNow(&g.State); ok {
		t.Fatal("consumed Justice for an already won hand")
	}
}

func TestKeepPlanetSlot(t *testing.T) {
	g := ruleFixture(JJoker)
	mustDo(t, g, Action{Kind: ASelect})
	g.Slots = 1
	g.Hand[1].Seal = SBlue
	g.addCons(TJudgement)
	g.addCons(TFool)
	b := NewSearchBot(DefaultParams(), 87)
	a, ok := b.clearForBlue(&g.State)
	if !ok || a.Kind != ASellCons || a.Idx != 0 {
		t.Fatalf("no room for end-of-round seal %+v", a)
	}
	g.Hand[1].Down = true
	if _, ok := b.clearForBlue(&g.State); ok {
		t.Fatal("counted a hidden seal")
	}
}

func TestForecastConsumesPlayedCards(t *testing.T) {
	s, e := envWith()
	s.Hand = cs("AH")
	s.Hand[0].Enh = EGlass
	s.HandsLeft, s.DiscLeft = 3, 0
	q := roller{e: *e(), hand: append([]Card(nil), s.Hand...), size: 1, hands: 3, need: 1000, rng: NewRNG(144)}
	one := q.e.Score(q.hand, nil, nil, nil)
	want(t, "one physical glass, no draws", q.playBlind(s, NewRNG(3)), one)
	if len(q.hand) != 0 || q.hands != 2 {
		t.Fatal("played the same card more than once")
	}
}

func TestForecastDeterministicAndReadOnly(t *testing.T) {
	g := ruleFixture(JRunner, JHologram, JGreenJoker)
	g.Ante, g.Blind, g.Boss = 5, 2, BHook
	p := DefaultParams()
	p.Deals = 8
	p.Forward = 1
	v := &Eval{p: &p, seed: 8282}
	hand := append([]Card(nil), g.Draw...)
	js := append([]Joker(nil), g.Jokers...)
	c1 := v.playThrough(&g.State, 4, 2, 8, p.Deals)
	if c1.n == 0 || math.IsNaN(c1.margin) || c1.failure < 0 || c1.failure > 1 {
		t.Fatalf("bad forecast %+v", c1)
	}
	if !reflect.DeepEqual(hand, g.Draw) || !reflect.DeepEqual(js, g.Jokers) {
		t.Fatal("simulation changed the deck")
	}
	for i, j := 0, len(g.Draw)-1; i < j; i, j = i+1, j-1 {
		g.Draw[i], g.Draw[j] = g.Draw[j], g.Draw[i]
	}
	c2 := v.playThrough(&g.State, 4, 2, 8, p.Deals)
	if c1 != c2 {
		t.Fatalf("deck order used in forecast %v %v", c1, c2)
	}
}

func TestAmberAcornHidesOrder(t *testing.T) {
	g := ruleFixture(JPhotograph, JJoker, JHangingChad)
	g.Blind, g.Boss = 2, BAmber
	mustDo(t, g, Action{Kind: ASelect})
	s1 := publicInventory(&g.State)
	g.Jokers[0], g.Jokers[1] = g.Jokers[1], g.Jokers[0]
	s2 := publicInventory(&g.State)
	if !reflect.DeepEqual(s1.Jokers, s2.Jokers) {
		t.Fatal("used face-down Joker order")
	}
}

func TestOrderBeforeDiscardingWin(t *testing.T) {
	// The usual copy priority points at The Family even though we have no quads.
	g := ruleFixture(JHalf, JBlueprint, JFamily)
	mustDo(t, g, Action{Kind: ASelect})
	g.Hand = cs("KS KC 9D 8H 5D 3C 2S 7H")
	g.HandsLeft, g.DiscLeft, g.Need = 1, 2, 1000
	b := NewSearchBot(DefaultParams(), 71)
	a := b.Act(&g.State)
	if a.Kind != AOrder || len(b.queue) != 1 {
		t.Fatalf("expected winning copy and queued play, got %+v %v", a, b.queue)
	}
	mustDo(t, g, a)
	a = b.Act(&g.State)
	if a.Kind != APlay {
		t.Fatalf("did not follow up %+v", a)
	}
	mustDo(t, g, a)
	if g.Phase != PhCash {
		t.Fatalf("did not win: %.0f", g.Chips)
	}
}

func TestLastChance(t *testing.T) {
	g := ruleFixture()
	mustDo(t, g, Action{Kind: ASelect})
	g.Hand = cs("AS QH 3C 8D 6H")
	g.HandsLeft, g.DiscLeft, g.Need = 1, 2, 1200
	opts := func() []option {
		return []option{{act: APlay, cards: []int{0}, score: 16}, {act: ADiscard, cards: []int{1, 2, 3, 4}}}
	}
	keep := func() []option { return lastChance(&g.State, g.NewEnv(0, 2), opts(), 1200-g.Chips) }
	if x := keep(); len(x) != 1 || x[0].act != ADiscard {
		t.Fatalf("wasted last hand %v", x)
	}
	g.Hand[0].Enh = ELucky
	if len(keep()) != 2 {
		t.Fatal("excluded a lucky play")
	}
	g.Hand[0].Enh = ENone
	g.Hand[4].Down = true
	if len(keep()) != 2 {
		t.Fatal("treated a face-down card as known")
	}
	g.Hand[4].Down = false
	g.Chips = 284
	g.Jokers = []Joker{newJoker(JMrBones)}
	if len(keep()) != 2 {
		t.Fatal("ignored a Mr. Bones rescue")
	}
	g.Jokers = nil
	g.Draw = nil
	if len(keep()) != 2 {
		t.Fatal("tried to force a discard with no available draws")
	}
}
func TestBossLocksDuringRollout(t *testing.T) {
	var q roller
	q.e.boss, q.e.mouth = BMouth, -1
	q.r[Pair], q.r[Flush] = 42, 288
	q.lockAfter(Pair)
	q.lockAfter(Flush)
	if q.e.mouth != int8(Pair) || q.r[Pair] != 42 || q.r[Flush] != 0 {
		t.Fatal("Mouth changed lock or sought wrong hand")
	}
	q.e.boss = BEye
	q.r[Flush] = 288
	q.lockAfter(Pair)
	if q.r[Pair] != 0 || q.r[Flush] != 288 {
		t.Fatal("Eye allowed a repeat")
	}
	q.lockAfter(Flush)
	if q.r[Flush] != 0 {
		t.Fatal("Eye ignored second played type")
	}
}

func TestSellForSpecificUpgrade(t *testing.T) {
	g := NewSim(5381, DCheckered, 7)
	j := newJoker(JGolden)
	j.ID = g.id()
	j.Cost = 6
	g.Jokers = []Joker{j}
	g.Money, g.Ante, g.Blind, g.Phase, g.Boss = 0, 5, 1, PhShop, BNone
	g.Packs = nil
	g.ShopV = nil
	g.Shop = []Item{{Kind: ItCons, Cons: PJupiter, Cost: 3}}
	p := DefaultParams()
	p.Bridge = 1
	b := NewSearchBot(p, 1)
	a := b.Act(&g.State)
	if a.Kind != ASellJoker || a.Idx != 0 || len(b.queue) != 1 {
		t.Fatalf("missed affordable planet via sale %+v", a)
	}
	mustDo(t, g, a)
	a = b.Act(&g.State)
	if a.Kind != ABuy || a.Idx != 0 {
		t.Fatalf("did not buy chosen planet: %+v", a)
	}
	mustDo(t, g, a)
	if g.Money != 0 || len(g.Cons) != 1 || g.Cons[0].Kind != PJupiter {
		t.Fatal("incorrect price or item")
	}
	g.Jokers = []Joker{j}
	g.Cons = nil
	g.Shop = []Item{{Kind: ItCons, Cons: PJupiter, Cost: 3}}
	for _, kind := range []JokerKind{JGolden, JMrBones, JLuchador, JCreditCard} {
		g.Jokers[0].Kind = kind
		g.Jokers[0].Eternal = kind == JGolden
		m := b.startMarket(&g.State)
		m.setBase()
		if x, _ := m.bridgeUpgrade(0); x >= 0 {
			t.Fatal("sacrificed protected joker")
		}
	}
}

func TestCrimsonRotatesBetweenPlaysOnly(t *testing.T) {
	g := ruleFixture(JHalf, JBlueprint, JJoker)
	g.Blind, g.Boss = 2, BCrimson
	g.Jokers[0].Debuff = true
	g.Jokers[2].Debuff = true
	g.Jokers[2].Perish = -1
	e := g.NewEnv(3, 2)
	eff := append([]int8(nil), e.eff...)
	q := roller{e: *e, rng: NewRNG(311)}
	q.refreshBoss(false)
	if !q.e.js[0].Debuff || q.e.js[1].Debuff {
		t.Fatal("discard rotated Crimson")
	}
	q.refreshBoss(true)
	if q.e.js[0].Debuff || !q.e.js[1].Debuff || !q.e.js[2].Debuff {
		t.Fatal("incorrect Crimson transition")
	}
	if !reflect.DeepEqual(eff, e.eff) || !g.Jokers[0].Debuff || g.Jokers[1].Debuff {
		t.Fatal("rollout changed other candidates")
	}
	q.refreshBoss(true)
	if !q.e.js[0].Debuff || q.e.js[1].Debuff {
		t.Fatal("did not re-enable prior target")
	}
}

func TestBellForcesRedraw(t *testing.T) {
	g := ruleFixture()
	g.Blind, g.Boss = 2, BCerulean
	q := roller{e: *g.NewEnv(2, 1), rng: NewRNG(82), hand: cs("2S 3S 4S 5S 6S 9D AD 9H"), draw: cs("TH 2H QH 8D 8C JH"), disc: 1, hands: 3, size: 8}
	q.dc = countCards(q.draw)
	q.hand[6].Forced = true
	for _, c := range q.e.gen(q.hand, nil) {
		ok := false
		for _, x := range c.idx[:c.n] {
			ok = ok || x == 6
		}
		if !ok {
			t.Fatalf("illegal hypothetical play %v", c)
		}
	}
	ix := q.discardToward(1 << 6)
	if !contains(ix, 6) || len(ix) > 5 {
		t.Fatal(ix)
	}
	q.applyDiscard(ix)
	n := 0
	for _, c := range q.hand {
		if c.Forced {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("redrawn hand has %d forced cards", n)
	}
}
func TestPlasmaPlanningIsDeckSpecific(t *testing.T) {
	g := ruleFixture(JCastle)
	m := market{p: &Params{PlasmaPlan: 1}, rounds: 12}
	if v := m.plasmaPlan(&g.State, .15); v != .15 {
		t.Fatal(v)
	}
	g.Deck = DPlasma
	if v := m.plasmaPlan(&g.State, .15); v <= .15 {
		t.Fatal(v)
	}
	g.Jokers[0].Debuff = true
	if v := m.plasmaPlan(&g.State, .15); v >= .15 {
		t.Fatal(v)
	}
}
