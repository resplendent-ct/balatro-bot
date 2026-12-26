package main

import (
	"math"
	"sort"
)

// engineHand estimates what we will want to repeat on an ordinary blind.
// Early in the run a few incidental high cards are not an engine.
func engineHand(s *State) HandType {
	if s.Deck == DCheckered && s.Hands[Flush].Level+2 >= s.Hands[Pair].Level {
		return Flush
	}
	best, bv := Pair, 0.0
	for k, h := range s.Hands {
		v := float64(h.Level-1)*4 + math.Sqrt(float64(h.Played))*1.4
		switch HandType(k) {
		case Pair:
			v += 1.5
		case TwoPair:
			if s.hasJ(JTrousers) {
				v += 4
			}
		case Straight:
			if s.hasJ(JRunner) {
				v += 5
			}
		case Flush:
			if s.hasJ(JTribe) {
				v += 4
			}
		case HighCard:
			v -= 2
		}
		if v > bv {
			best, bv = HandType(k), v
		}
	}
	return best
}

func pocket(c *Card, s *State) float64 {
	if c.Down || c.Debuff {
		return 0
	}
	v := 0.
	if c.Seal == SBlue && s.usedC() < s.CSlots {
		v = 7.5
	}
	if c.Enh == EGold {
		v += 3
		if c.Seal == SRed {
			v += 3
		}
	}
	if s.hasJ(JMime) {
		v *= 1.6
	}
	return v
}
func (s *State) discardValue(e *Env, idx []int, main HandType) float64 {
	var pl [5]Card
	first := s.DiscUsed == 0
	v, faces, n := 0., 0, 0
	room := s.CSlots - s.usedC()
	for _, x := range idx {
		c := &s.Hand[x]
		if c.Down {
			continue
		}
		pl[n] = *c
		n++
		if c.Debuff {
			continue
		}
		if c.Seal == SPurple && room > 0 {
			v += 3.0
			room--
		}
		if e.isFace(c) {
			faces++
		}
		v -= .6 * pocket(c, s)
		if c.Enh == ESteel {
			v -= .38
		}
		if first && len(idx) == 1 && s.hasJ(JTrading) {
			v += 3.7
			if c.Enh != ENone || c.Ed != EdNone || c.Seal != SNone {
				v -= 3
			}
			v -= math.Max(0, e.cardPower(c)-3) * .065
		}
	}
	for i := range e.js {
		if e.eff[i] < 0 {
			continue
		}
		j := e.js[e.eff[i]]
		switch j.Kind {
		case JGreenJoker:
			if j.N > 0 {
				v -= 2.8
			}
		case JDelayedGrat:
			if first {
				v -= 2 * float64(s.DiscLeft)
			}
		case JRamen:
			v -= .18 * float64(len(idx))
		case JFaceless:
			if faces >= 3 {
				v += 5
			}
		case JBurnt:
			if first && n == len(idx) {
				ty, _, _ := classify(pl[:n], e.fl)
				if ty == main {
					v += 9
				} else if ty == Pair || ty == TwoPair || ty == Straight || ty == Flush {
					v += 2.8
				} else {
					v += 1
				}
			}
		case JYorick:
			v += .52 * float64(len(idx))
		case JMail, JCastle, JHitTheRoad:
			for k := range pl[:n] {
				c := &pl[k]
				if c.Debuff {
					continue
				}
				if j.Kind == JMail && c.Rank == j.T && c.Enh != EStone {
					v += 5
				}
				if j.Kind == JCastle && isSuit(c, j.T, e.fl.smeared) {
					v += .9
				}
				if j.Kind == JHitTheRoad && c.Rank == 11 && c.Enh != EStone {
					v += .6
				}
			}
		}
	}
	if s.Deck == DGreen {
		v -= 1
	}
	return v
}

// returns a shortlist of discards that can level a hand, pay, or protect a useful held card
func extraDiscards(s *State, env *Env, plays []option, forced int, add func(option)) {
	if s.DiscLeft == 0 || forced >= 0 {
		return
	}
	main := engineHand(s)
	put := func(cards []int) {
		if len(cards) > 0 && len(cards) <= 5 {
			add(option{act: ADiscard, cards: cards, why: "discard for growth"})
		}
	}
	if s.DiscUsed == 0 && s.hasJ(JBurnt) {
		for _, o := range plays {
			if o.kind == main {
				put(o.cards)
				break
			}
		}
	}
	trade := s.DiscUsed == 0 && s.hasJ(JTrading)
	maxVal := -1e9
	best := -1
	var good []int
	var faces []int
	for i := range s.Hand {
		c := &s.Hand[i]
		if c.Down {
			continue
		}
		v := s.discardValue(env, []int{i}, main)
		if trade && v > maxVal {
			maxVal, best = v, i
		}
		if (c.Seal == SPurple || s.hasJ(JMail) || s.hasJ(JCastle) || s.hasJ(JHitTheRoad)) && v > 0 && !trade && len(good) < 5 {
			good = append(good, i)
		}
		if s.hasJ(JFaceless) && env.isFace(c) && len(faces) < 3 && pocket(c, s) == 0 {
			faces = append(faces, i)
		}
	}
	if best >= 0 {
		put([]int{best})
	}
	if len(faces) == 3 {
		put(faces)
	}
	put(good)
}

func (s *State) playValue(e *Env, o *option, main HandType, last bool) float64 {
	pl, held := s.take(o.cards)
	var out Out
	e.previewPlay(pl, held, nil, &out)
	v := out.Money + float64(out.Tarots)*2.6
	if s.PlayedRound == 0 && len(pl) == 1 && !pl[0].Debuff {
		c := &pl[0]
		if s.hasJ(JDna) {
			v += extraCardValue(s, c)
		}
		if s.hasJ(JSixthSense) && s.usedC() < s.CSlots && c.Rank == 6 && c.Enh == ENone && c.Seal == SNone && c.Ed == EdNone {
			v += 3.7
		}
	}
	for i := range pl {
		c := &pl[i]
		if c.Debuff {
			continue
		}
		if c.Enh == EGlass && out.Mask&(1<<i) != 0 {
			v -= 1.35
		}
		if !last {
			v -= .58 * pocket(c, s)
		}
	}
	if last {
		room := s.CSlots - s.usedC()
		for i := range held {
			c := &held[i]
			if c.Seal == SBlue && !c.Debuff {
				if room <= 0 {
					if c.Enh == EGold {
						v += 3
					}
					continue
				}
				room--
				if o.kind != main {
					v -= 4.6
				}
			}
			v += pocket(c, s)
		}
	}
	if s.Ante >= 8 && s.Blind == 2 && !s.Endless {
		return 0
	}
	for i := range out.Js {
		if i >= len(s.Jokers) || s.Jokers[i].Debuff {
			continue
		}
		j := &out.Js[i]
		d := j.N - s.Jokers[i].N
		switch j.Kind {
		case JRunner, JSquare, JWee:
			v += d * .235
		case JRideTheBus, JTrousers, JGreenJoker:
			v += math.Max(-9, d*1.8)
		case JVampire, JObelisk:
			v += math.Max(-11, 15*d)
		case JSupernova:
			if o.kind == main {
				v += 1.8
			}
		case JSpace:
			if o.kind == main {
				v += 1.45
			}
		case JCardSharp:
			if o.kind == main && !last {
				v += .4
			}
		case JSelzer:
			if !last {
				v -= 1
			}
		}
	}
	if o.kind == main {
		v += .18
	}
	return v
}

// Only spend a surplus hand when an independent winning play is retained.
// The two plays share no cards. Bosses that move or lock cards are excluded.
func (b *SearchBot) harvest(s *State, e *Env, win *option, plays []option, need float64) (Action, bool) {
	if s.Ante >= 8 && s.Blind == 2 && !s.Endless {
		return Action{}, false
	}
	if e.boss == BSerpent || e.boss == BCerulean || e.boss == BHook || e.boss == BCrimson || e.boss == BTooth || e.boss == BOx {
		return Action{}, false
	}
	main := engineHand(s)
	var mask uint64
	for _, x := range win.cards {
		mask |= 1 << x
	}
	pl, _ := s.take(win.cards)
	if randomEnv(e, pl) {
		return Action{}, false
	}
	var free []int
	for i := range s.Hand {
		if mask&(1<<i) != 0 {
			continue
		}
		c := &s.Hand[i]
		if c.Down || pocket(c, s) > 0 || e.holdWorth(c) || c.Enh == ESteel {
			continue
		}
		free = append(free, i)
	}
	if len(free) == 0 {
		return Action{}, false
	}
	if s.DiscLeft > 0 && !s.hasJ(JBlackboard) {
		e2 := *e
		e2.disc--
		if e2.previewPlay(pl, nil, nil, nil) >= need {
			search := false
			if s.hasJ(JCastle) || s.hasJ(JMail) || s.hasJ(JYorick) || s.hasJ(JFaceless) {
				search = true
			}
			for i := range s.Draw {
				c := &s.Draw[i]
				if !c.Debuff && (c.Enh == EGold || ((c.Seal == SPurple || c.Seal == SBlue) && s.usedC() < s.CSlots)) {
					search = true
					break
				}
			}
			val, cut := .08, []int(nil)
			test := func(a []int) {
				if len(a) < 1 || len(a) > 5 {
					return
				}
				v := s.discardValue(e, a, main)
				if search && len(s.Draw) > 0 {
					v += .12 * float64(len(a))
				}
				if v > val {
					next := afterAction(s, e, &option{act: ADiscard, cards: a})
					next.disc--
					if next.previewPlay(pl, nil, nil, nil) >= need {
						val, cut = v, a
					}
				}
			}
			for _, x := range free {
				test([]int{x})
			}
			sort.SliceStable(free, func(i, k int) bool {
				return s.discardValue(e, []int{free[i]}, main) > s.discardValue(e, []int{free[k]}, main)
			})
			for k := 2; k <= min(len(free), 5); k++ {
				test(free[:k])
			}
			if len(cut) > 0 {
				return Action{Kind: ADiscard, Cards: cut, Why: "use spare discard with winning hand held"}, true
			}
		}
	}
	if s.HandsLeft < 2 || s.Deck == DGreen || s.hasJ(JIceCream) || s.hasJ(JSelzer) || s.hasJ(JBlackboard) || s.hasJ(JObelisk) || e.boss == BEye || e.boss == BMouth || e.boss == BArm || e.boss == BMark || e.boss == BFish {
		return Action{}, false
	}
	grow := (s.PlayedRound == 0 && (s.hasJ(JDna) || s.hasJ(JSixthSense))) || s.hasJ(JGreenJoker) || s.hasJ(JRideTheBus) || s.hasJ(JSquare) || s.hasJ(JWee) || s.hasJ(JRunner) || s.hasJ(JTrousers) || s.hasJ(JSupernova) || s.hasJ(JSpace)
	if !grow {
		return Action{}, false
	}
	e2 := *e
	e2.left--
	if e2.previewPlay(pl, nil, nil, nil) < need*1.02 {
		return Action{}, false
	}
	bv := 1.3
	var best []int
	test := func(idx []int) {
		if len(idx) == 0 || len(idx) > 5 {
			return
		}
		for _, x := range idx {
			if mask&(1<<x) != 0 {
				return
			}
		}
		c, h := s.take(idx)
		score := e.previewPlay(c, h, nil, nil)
		if score <= 0 || score >= need || randomEnv(e, c) {
			return
		}
		ht, _, _ := classify(c, e.fl)
		o := option{kind: ht, cards: idx}
		v := s.playValue(e, &o, main, false)
		if v > bv {
			o.act = APlay
			next := afterAction(s, e, &o)
			next.left--
			next.hands[ht].Played++
			next.hands[ht].PlayedRound++
			if next.previewPlay(pl, nil, nil, nil)+score >= need {
				bv, best = v, idx
			}
		}
	}
	for _, x := range free {
		test([]int{x})
	}
	openingPlays(s, e, func(o option) { test(o.cards) })
	if len(free) >= 4 {
		test(free[:4])
	}
	for _, o := range plays {
		if o.score < need {
			test(o.cards)
		}
	}
	if best != nil {
		return b.playAction(s, e, best, "grow counters before a held win"), true
	}
	return Action{}, false
}
