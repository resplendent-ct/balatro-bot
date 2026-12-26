package main

import (
	"math"
	"sort"
)

// afterAction updates the visible counters that affect the next hand in a
// rollout. The simulation uses only the unordered set of unseen cards.
func afterAction(s *State, e *Env, o *option) Env {
	a := *e
	if o.act == APlay {
		pl, held := s.take(o.cards)
		var out Out
		a.previewPlay(pl, held, nil, &out)
		if len(out.Js) == len(a.js) {
			a.js = out.Js
		}
		if a.boss == BArm && a.hands[out.Type].Level > 1 {
			a.hands[out.Type].Level--
		}
		a.played++
		a.first = false
		a.money += int(math.Round(out.Money))
		return a
	}
	if len(a.js) == 0 {
		return a
	}
	a.js = append([]Joker(nil), a.js...)
	pl, _ := s.take(o.cards)
	ht, _, _ := classify(pl, a.fl)
	for i, x := range a.eff {
		if x < 0 {
			continue
		}
		j := &a.js[x]
		if s.DiscUsed == 0 {
			if j.Kind == JBurnt {
				a.hands[ht].Level++
			}
			if j.Kind == JTrading && len(pl) == 1 {
				a.money += 3
				a.short++
			}
		}
		if int(x) != i {
			continue
		}
		switch j.Kind {
		case JGreenJoker:
			j.N = math.Max(0, j.N-1)
		case JRamen:
			j.N = math.Max(1, j.N-.01*float64(len(pl)))
		case JCastle:
			for k := range pl {
				if !pl[k].Down && isSuit(&pl[k], j.T, a.fl.smeared) {
					j.N += 3
				}
			}
		case JHitTheRoad:
			for k := range pl {
				if !pl[k].Down && pl[k].Rank == 11 && pl[k].Enh != EStone && !pl[k].Debuff {
					j.N += .5
				}
			}
		case JYorick:
			j.addDiscards(len(pl))
		}
	}
	return a
}

// Card effects are evaluated left to right. Consider each first scoring card
// for Hanging Chad, and move X-Mult finishes behind +Mult before ranking plays.
func (b *SearchBot) fineOrder(s *State, e *Env, plays []option) {
	chad := s.hasJ(JHangingChad)
	vary := chad || s.hasJ(JPhotograph) || s.hasJ(JAncient) || s.hasJ(JIdol) || s.hasJ(JTriboulet) || s.hasJ(JBloodstone)
	for i := range s.Hand {
		c := &s.Hand[i]
		if !c.Down && (c.Enh == EGlass || c.Ed == EdPoly) {
			vary = true
		}
	}
	if !vary {
		return
	}
	for i := range plays {
		o := &plays[i]
		if len(o.cards) < 2 || o.score <= 0 {
			continue
		}
		pl, held := s.take(o.cards)
		test := func(indices []int) {
			var cs [5]Card
			for k, x := range indices {
				cs[k] = s.Hand[x]
			}
			if sc := e.previewPlay(cs[:len(indices)], held, nil, nil); sc > o.score {
				o.score = sc
				o.cards = append([]int(nil), indices...)
			}
		}
		idx := append([]int(nil), o.cards...)
		for l, r := 0, len(idx)-1; l < r; l, r = l+1, r-1 {
			idx[l], idx[r] = idx[r], idx[l]
		}
		test(idx)
		for k := range idx {
			if chad {
				idx[0], idx[k] = idx[k], idx[0]
				test(idx)
				idx[0], idx[k] = idx[k], idx[0]
			} else {
				l := len(pl) - 1
				idx[l], idx[k] = idx[k], idx[l]
				test(idx)
				idx[l], idx[k] = idx[k], idx[l]
			}
		}
	}
	sort.SliceStable(plays, func(i, j int) bool { return plays[i].score > plays[j].score })
}

func moreOptions(s *State, e *Env, plays []option, forced int, add func(option)) {
	if len(plays) == 0 {
		return
	}
	main := engineHand(s)
	keep := uint32(0)
	cash := false
	var red, black []int
	for i := range s.Hand {
		c := &s.Hand[i]
		if c.Down {
			continue
		}
		if pocket(c, s) > 0 || e.holdWorth(c) {
			keep |= 1 << i
			cash = true
		}
		if flushSuit(c, Spades, e.fl.smeared) || flushSuit(c, Clubs, e.fl.smeared) {
			black = append(black, i)
		} else {
			red = append(red, i)
		}
	}
	if forced >= 0 {
		return
	}
	disc := func(indices []int) {
		if s.DiscLeft > 0 && len(indices) > 0 && len(indices) <= 5 {
			add(option{act: ADiscard, cards: indices, why: "improve held effects"})
		}
	}
	if s.hasJ(JBlackboard) {
		if len(red) > 5 {
			red = red[:5]
		}
		disc(red)
	}
	if cash {
		disc(e.throwAway(s.Hand, keep))
		dc := countCards(s.Draw)
		rf := e.makeRefs()
		ps := e.plans(s.Hand, &dc, max(1, s.DiscLeft), &rf, nil)
		if len(ps) > 0 {
			disc(e.throwAway(s.Hand, ps[0].keep|keep))
		}
	}
	if s.hasJ(JSquare) || s.hasJ(JRideTheBus) || s.hasJ(JWee) || s.hasJ(JBlackboard) || s.hasJ(JObelisk) || cash {
		peak := -1e8
		var pick option
		for _, o := range plays {
			if o.score <= 0 {
				continue
			}
			v := s.playValue(e, &o, main, false) + 2.0*math.Log((1+o.score)/(1+plays[0].score))
			if v > peak {
				peak, pick = v, o
			}
		}
		if peak > -1e7 {
			pick.why = "build counters"
			add(pick)
		}
	}
	if s.hasJ(JCardSharp) || s.hasJ(JSupernova) || s.hasJ(JSpace) {
		for _, o := range plays {
			if o.kind == main && o.score > 0 {
				o.why = "repeat " + handNames[main]
				add(o)
				break
			}
		}
	}
}

// When there are several ways to win, the highest raw score may unnecessarily
// consume a blue seal, a gold card, or an irreplaceable glass card. Also keep
// one low-cost winning play of each type for the final choice.
func (s *State) preservation() ([]float64, bool) {
	penalty := make([]float64, len(s.Hand))
	matters := false
	for i := range s.Hand {
		c := &s.Hand[i]
		if c.Down || c.Debuff {
			continue
		}
		penalty[i] = pocket(c, s)
		if c.Enh == EGlass {
			penalty[i] += 1.25
		}
		matters = matters || penalty[i] > 0
	}
	return penalty, matters
}
