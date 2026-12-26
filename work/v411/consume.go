package main

import (
	"math"
	"sort"
)

// Using consumables on cards: which targets, and what the change is worth.

// worth of a card to the deck, for deciding what to upgrade, copy or destroy
func deckWorth(e *Env, c *Card, main HandType) float64 {
	d := *c
	d.Debuff = false
	v := e.cardPower(&d)
	if d.Enh == EStone {
		v = 20
	}
	switch d.Seal {
	case SBlue:
		v += 270
	case SPurple:
		v += 130
	case SRed:
		v += 105
	case SGold:
		v += 55
	}
	if d.Enh == ESteel {
		v += 120
	}
	if d.Enh == EGold {
		v += 108
	}
	if e.holdWorth(&d) {
		v += 80
	}
	return v
}

// targetsFor picks hand cards for a targeted consumable. ok is false when no good target exists.
func (b *SearchBot) targetsFor(s *State, k CKind) ([]int, bool) {
	e := s.NewEnv(max(0, s.HandsLeft-1), s.DiscLeft)
	main := s.mainHand()
	type wc struct {
		i int
		v float64
	}
	var l []wc
	for i := range s.Hand {
		if s.Hand[i].Down {
			continue
		}
		l = append(l, wc{i, deckWorth(e, &s.Hand[i], main)})
	}
	if len(l) == 0 {
		return nil, false
	}
	sort.Slice(l, func(a, c int) bool { return l[a].v > l[c].v })
	pickTop := func(n int, ok func(c *Card) bool) ([]int, bool) {
		var t []int
		for _, x := range l {
			if len(t) < n && ok(&s.Hand[x.i]) {
				t = append(t, x.i)
			}
		}
		return t, len(t) > 0
	}
	plain := func(c *Card) bool { return c.Enh == ENone }
	switch k {
	case TMagician, TEmpress, THierophant:
		return pickTop(2, plain)
	case TJustice, TLovers:
		return pickTop(1, plain)
	case TChariot:
		if s.hasJ(JBaron) {
			if t, ok := pickTop(1, func(c *Card) bool { return plain(c) && c.Rank == 13 }); ok {
				return t, ok
			}
		}
		if t, ok := pickTop(1, func(c *Card) bool { return plain(c) && (c.Seal == SBlue || c.Seal == SRed) }); ok {
			return t, true
		}
		for z := len(l) - 1; z >= 0; z-- {
			if plain(&s.Hand[l[z].i]) {
				return []int{l[z].i}, true
			}
		}
		return nil, false
	case TDevil:
		if t, ok := pickTop(1, func(c *Card) bool { return plain(c) && (c.Seal == SBlue || c.Seal == SRed) }); ok {
			return t, true
		}
		for z := len(l) - 1; z >= 0; z-- {
			if plain(&s.Hand[l[z].i]) {
				return []int{l[z].i}, true
			}
		}
		return nil, false
	case TTower:
		return []int{l[len(l)-1].i}, plain(&s.Hand[l[len(l)-1].i])
	case XDejaVu, XAura, XCryptid, XTalisman:
		return pickTop(1, func(c *Card) bool {
			return (k != XAura || c.Ed == EdNone) && (k == XAura || k == XCryptid || c.Seal == SNone)
		})
	case XTrance, XMedium:
		for z := len(l) - 1; z >= 0; z-- {
			if s.Hand[l[z].i].Seal == SNone {
				return []int{l[z].i}, true
			}
		}
		return nil, false
	case THangedMan:
		var t []int
		for z := len(l) - 1; z >= 0 && len(t) < 2; z-- {
			c := &s.Hand[l[z].i]
			if c.Enh == ENone && c.Seal == SNone && c.Ed == EdNone {
				t = append(t, l[z].i)
			}
		}
		return t, len(t) > 0
	case TDeath:
		if b.P.Charge > 0 {
			return b.deathPair(s, e, main)
		}
		// the left card becomes the right one, so the weak card must sit to the left
		bestI, worst := l[0].i, -1
		for _, x := range l[:min(3, len(l))] {
			for z := len(l) - 1; z > 2; z-- {
				if l[z].i < x.i && worst < 0 {
					bestI, worst = x.i, l[z].i
				}
			}
			if worst >= 0 {
				break
			}
		}
		if worst < 0 {
			return nil, false
		}
		return []int{worst, bestI}, true
	case TStrength:
		// turn cards into pairs or better, or lift weak ranks
		var cnt [16]int
		for i := range s.Hand {
			if !s.Hand[i].Down && s.Hand[i].Enh != EStone {
				cnt[s.Hand[i].Rank]++
			}
		}
		type sv struct {
			i int
			v float64
		}
		var q []sv
		for i := range s.Hand {
			c := &s.Hand[i]
			if c.Down || c.Enh == EStone || c.Rank == 14 {
				continue
			}
			v := float64(cnt[c.Rank+1]*3) - float64((cnt[c.Rank]-1)*4)
			d := *c
			d.Rank++
			v += (deckWorth(e, &d, main) - deckWorth(e, c, main)) / 20
			q = append(q, sv{i, v})
		}
		sort.Slice(q, func(a, c int) bool { return q[a].v > q[c].v })
		var t []int
		for z := 0; z < len(q) && z < 2; z++ {
			if q[z].v > 0 {
				t = append(t, q[z].i)
			}
		}
		return t, len(t) > 0
	case TStar, TMoon, TSun, TWorld:
		su := map[CKind]Suit{TStar: Diamonds, TMoon: Clubs, TSun: Hearts, TWorld: Spades}[k]
		var t []int
		for z := len(l) - 1; z >= 0 && len(t) < 3; z-- { // weakest first, wrong suit only
			c := &s.Hand[l[z].i]
			if c.Enh != EStone && c.Enh != EWild && c.Suit != su {
				t = append(t, l[z].i)
			}
		}
		// prefer completing a flush in this hand with high cards
		return t, len(t) > 0
	}
	return nil, false
}

// after applies a consumable to a copy of the state. ok is false when it can't be used that way.
func (s *State) after(k CKind, t []int) (*State, bool) {
	g := &Sim{State: *s.clone(), rng: NewRNG(7)}
	g.State.Cons = nil
	g.State.Shop, g.State.Packs, g.State.PackItems = nil, nil, nil
	if !g.State.CanUse(k, t) || g.useCons(k, t) != nil {
		return nil, false
	}
	return &g.State, true
}

// deckGain is the change in log-score from a changed deck, on the same deals as before.
func (b *SearchBot) deckGain(v *Eval, s, u *State) float64 {
	n := b.P.Deals * 2
	one := func(x *State, st int) build {
		t := *x
		js := make([]Joker, len(x.Jokers))
		for i, k := range bestOrder(x.Jokers) {
			js[i] = x.Jokers[k]
		}
		t.Jokers = js
		t.BossOff, t.Phase = true, PhShop
		env := t.NewEnv(0, 0)
		return env.runDeals(v.deals(&t, env.fl, env.face, t.roundHands(), t.roundDisc(), t.curHandSize(), n, deckHash(&t)), st)
	}
	if b.gainRound != s.Round || b.gainHash != deckHash(s) || b.gainJ != len(s.Jokers) {
		b.gainBase = one(s, -1)
		b.gainRound, b.gainHash, b.gainJ = s.Round, deckHash(s), len(s.Jokers)
	}
	return one(u, b.gainBase.strat).mean - b.gainBase.mean
}

// bestTargets tries several sets of cards for a deck-changing consumable and returns the best one
// with the log-score it adds for the rest of the run.
func (b *SearchBot) bestTargets(s *State, k CKind) (best []int, gain float64, ok bool) {
	t, ok := b.targetsFor(s, k)
	if !ok {
		return nil, 0, false
	}
	if b.P.Smart == 0 || (b.P.Gold > 0 && (k == TChariot || k == XCryptid || k == XDejaVu || k == TDeath || k == TDevil)) {
		return t, math.NaN(), true
	}
	sets := [][]int{t}
	switch k {
	case TMagician, TEmpress, THierophant, TJustice, TLovers, TChariot, XDejaVu, XAura, XCryptid:
		e := s.NewEnv(max(0, s.HandsLeft-1), s.DiscLeft)
		var idx []int
		for i := range s.Hand {
			if c := &s.Hand[i]; !c.Down && (c.Enh == ENone || k == XDejaVu && c.Seal == SNone || k == XAura && c.Ed == EdNone || k == XCryptid) {
				idx = append(idx, i)
			}
		}
		m := s.mainHand()
		sort.Slice(idx, func(a, c int) bool {
			return deckWorth(e, &s.Hand[idx[a]], m) > deckWorth(e, &s.Hand[idx[c]], m)
		})
		w := len(t)
		for i := 1; i+w <= len(idx) && len(sets) < 5; i++ {
			sets = append(sets, append([]int(nil), idx[i:i+w]...))
		}
	}
	gain = -1e18
	v := b.ev
	if v == nil {
		v = &Eval{p: &b.P, seed: b.n, cache: map[dealKey]*deals{}}
		b.ev = v
	}
	for _, t := range sets {
		u, ok := s.after(k, t)
		if !ok {
			continue
		}
		if g := b.deckGain(v, s, u); g > gain {
			gain, best = g, t
		}
	}
	return best, gain, best != nil
}

// mainHand is the poker hand the run is built on: levels first, then what has been played.
func (s *State) mainHand() HandType {
	best, bv := Pair, -1.0
	for t := HandType(0); t < NumHands; t++ {
		v := float64(s.Hands[t].Level-1)*3 + float64(s.Hands[t].Played)
		if v > bv {
			bv, best = v, t
		}
	}
	return best
}

func (s *State) mainSuit() Suit {
	c := countCards(s.fullDeck())
	b := Suit(0)
	for i := range c.suit {
		if c.suit[i] > c.suit[b] {
			b = Suit(i)
		}
	}
	return b
}

// useInHand spends consumables that help now or simply should not sit in a slot.
func (b *SearchBot) useInHand(s *State) (Action, bool) {
	for i := range s.Cons {
		k := s.Cons[i].Kind
		if !b.wantUse(s, k) {
			continue
		}
		if k == TJustice && b.P.Charge > 0 {
			if t, ok := b.glassNow(s); ok && s.CanUse(k, t) {
				return Action{Kind: AUse, Idx: i, Cards: t, Why: "glass on a scoring card"}, true
			}
			continue
		}
		if _, ok := cTargets[k]; ok {
			if t, g, ok := b.bestTargets(s, k); ok && s.CanUse(k, t) && !(g < 0 && s.usedC() < s.CSlots) {
				return Action{Kind: AUse, Idx: i, Cards: t}, true
			}
			continue
		}
		if s.CanUse(k, nil) {
			return Action{Kind: AUse, Idx: i}, true
		}
	}
	if b.P.Charge > 0 {
		return b.clearForBlue(s)
	}
	return Action{}, false
}

func (b *SearchBot) wantUse(s *State, k CKind) bool {
	switch k {
	case TStar, TMoon, TSun, TWorld:
		su := map[CKind]Suit{TStar: Diamonds, TMoon: Clubs, TSun: Hearts, TWorld: Spades}[k]
		return s.mainSuit() == su || s.usedC() >= s.CSlots || s.mainHand() != Flush
	case TFool:
		l := s.LastTP
		return isPlanet(l) || l == TJudgement || l == THermit || l == TTemperance || l == TEmperor || l == THighPriestess || l == TDeath || l == THangedMan
	case THermit:
		if b.P.Charge > 0 {
			return hermitNow(s)
		}
		return s.Money >= 18 || (s.Ante >= 8 && s.Blind == 2)
	case XWraith:
		return s.Money < 8
	case XAnkh, XHex:
		return len(s.Jokers) <= 1
	case XImmolate:
		return len(s.Hand) >= 7 // it takes 5 cards, and no new ones are drawn
	case XOuija, XSigil, XEctoplasm:
		return true
	case THighPriestess, TEmperor:
		return true
	}
	if isPlanet(k) && s.Vouchers[VObservatory] {
		return planetHand[k] != s.mainHand()
	}
	return true
}

func (b *SearchBot) weakest(s *State) int {
	v := &Eval{p: &b.P, seed: b.n, cache: map[dealKey]*deals{}}
	h := deckHash(s)
	best, bv := -1, -1e18
	t := *s
	t.BossOff = true
	t.Phase = PhShop
	for i := range s.Jokers {
		if s.Jokers[i].Eternal {
			continue
		}
		u := t
		u.Jokers = append(append([]Joker(nil), s.Jokers[:i]...), s.Jokers[i+1:]...)
		if x, _ := v.Value(&u, h); x > bv {
			bv, best = x, i
		}
	}
	return best
}
