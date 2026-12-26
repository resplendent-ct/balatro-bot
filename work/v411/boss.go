package main

// A new lock changes which draws are useful. Do not spend the remaining
// discards trying to make hands which the boss will score as zero.
func (q *roller) lockAfter(ht HandType) {
	switch q.e.boss {
	case BMouth:
		if q.e.mouth < 0 {
			q.e.mouth = int8(ht)
		}
		for k := range q.r {
			if int8(k) != q.e.mouth {
				q.r[k] = 0
			}
		}
	case BEye:
		q.r[ht] = 0
	}
}

// The Hook removes two cards before any held effects pay. Preview the
// removals in the rollout's own random draw, without advancing it twice.
func removeForHook(held []Card, r *RNG) []Card {
	for k := 0; k < 2 && len(held) > 0; k++ {
		i := r.N(len(held))
		held = append(held[:i], held[i+1:]...)
	}
	return held
}

// On the Fish a redraw after a play is face down. When a discard remains,
// replacing those backs restores a visible hand. No ranks are inspected.
func (q *roller) clearFish() {
	if q.newBacks == 0 {
		return
	}
	n := q.newBacks
	q.newBacks = 0
	if q.disc <= 0 || len(q.draw) == 0 {
		return
	}
	n = min(min(n, 5), len(q.hand))
	if n == 0 {
		return
	}
	var ix [5]int
	for i := 0; i < n; i++ {
		ix[i] = len(q.hand) - 1 - i
	}
	q.applyDiscard(ix[:n])
}

// A surplus hand can act as a draw when there is no legal scoring play.
// Keep the current draw for the locked type, using only unrelated cards.
func blockedDraw(s *State, e *Env, ps []plan, forced int, add func(option)) {
	if s.HandsLeft < 2 || forced >= 0 || len(s.Draw) == 0 || !(e.boss == BMouth && e.mouth >= 0 || e.boss == BEye) {
		return
	}
	n := 0
	for _, p := range ps {
		if p.val <= 0 || p.keep == 0 {
			continue
		}
		idx := e.throwAway(s.Hand, p.keep)
		if len(idx) == 0 || faceDown(s, idx) {
			continue
		}
		pl, he := s.take(idx)
		h, _, _ := classify(pl, e.fl)
		sc := e.previewPlay(pl, he, nil, nil)
		add(option{act: APlay, cards: idx, kind: h, score: sc, why: "keep the draw allowed by the boss"})
		n++
		if n >= 3 {
			break
		}
	}
}

// A new Cerulean Bell target is chosen after the old one leaves the hand.
// For Crimson Heart, the previously disabled Joker can score again after a
// play, and a different active Joker is disabled. These are private samples
// drawn by the bot; no change is made to the actual board or other rollouts.
func (q *roller) refreshBoss(played bool) {
	switch q.e.boss {
	case BCerulean:
		if len(q.hand) == 0 {
			return
		}
		for i := range q.hand {
			if q.hand[i].Forced {
				return
			}
		}
		q.hand[q.rng.N(len(q.hand))].Forced = true
	case BCrimson:
		if !played || len(q.e.js) == 0 {
			return
		}
		n := 0
		for _, j := range q.e.js {
			if !j.Debuff && j.Perish >= 0 {
				n++
			}
		}
		if n == 0 {
			return
		}
		k := q.rng.N(n)
		js := append([]Joker(nil), q.e.js...)
		for i := range js {
			j := &js[i]
			if j.Perish < 0 {
				continue
			}
			if j.Debuff {
				j.Debuff = false
				continue
			}
			j.Debuff = k == 0
			k--
		}
		q.e.eff = nil
		q.e.setJokers(js)
		q.r = q.e.makeRefs()
	}
}

func (q *roller) discardToward(keep uint32) []int {
	idx := q.e.throwAway(q.hand, keep)
	if q.e.boss != BCerulean {
		return idx
	}
	return requireMarked(q.hand, idx)
}

func includeForced(c *cand, hand []Card, forced uint8) {
	for _, i := range c.idx[:c.n] {
		if forced == i {
			return
		}
	}
	if c.n < 5 {
		c.idx[c.n] = forced
		c.n++
		return
	}
	// Keep straights and groups intact when the forced card can stand in
	// for the same rank. Otherwise sacrifice one of the five.
	for i, x := range c.idx {
		if !hand[x].Forced && hand[x].Rank == hand[forced].Rank && hand[x].Enh != EStone && hand[forced].Enh != EStone {
			c.idx[i] = forced
			return
		}
	}
	for i := 4; i >= 0; i-- {
		if !hand[c.idx[i]].Forced {
			c.idx[i] = forced
			return
		}
	}
}
