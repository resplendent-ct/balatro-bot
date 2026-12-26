package main

import "math"

// The cached shop estimates compare many builds against the same snapshots.
// Those snapshots follow a fixed drawing plan. A candidate can score a
// different hand on a snapshot, so it is useful to check the next blind with
// a second, fully sequential play-through. Every play consumes the actual
// cards selected and advances counters before the next draw.
type forecast struct {
	margin, failure float64
	n               int
}

func (v *Eval) playThrough(t *State, h, d, size, n int) forecast {
	if v.p.Forward <= 0 || t.Ante < 2 {
		return forecast{}
	}
	s := *t
	s.BossOff = false
	s.Phase = PhBlind
	s.PlayedRound, s.DiscUsed, s.Mouth = 0, 0, -1
	for i := range s.Hands {
		s.Hands[i].PlayedRound = 0
	}
	boss := s.boss()
	deck := s.fullDeck()
	sortInventory(deck)
	for i := range deck {
		c := &deck[i]
		c.Down, c.Forced = false, false
		c.Debuff = bossDebuffs(boss, c, s.hasJ(JPareidolia), s.hasJ(JSmeared))
	}
	if boss == BVerdant {
		for _, j := range s.Jokers {
			if !j.Eternal {
				for i := range deck {
					deck[i].Debuff = false
				}
				break
			}
		}
	}
	s.Draw, s.Hand, s.Gone = deck, nil, nil
	switch boss {
	case BWater:
		d = 0
	case BManacle:
		size--
	case BNeedle:
		h = 1
	}
	need := s.needFor(s.Ante, s.Blind, boss)
	if need <= 0 || h <= 0 || size <= 0 {
		return forecast{}
	}
	s.HandsLeft, s.DiscLeft = h, d
	env := s.NewEnv(h-1, d)
	counts := countCards(deck)
	rf := env.makeRefs()
	draw := make([]Card, len(deck))
	trials := max(4, min(24, n/2))
	cbuf := make([]cand, 0, 32)
	pbuf := make([]plan, 0, 24)
	f := forecast{n: trials}
	for k := 0; k < trials; k++ {
		copy(draw, deck)
		q := roller{e: *env, draw: draw, dc: counts, need: need, hands: h, disc: d, size: size, r: rf, rng: NewRNG(v.seed*5003 + uint64(k)*47 + 991), cbuf: cbuf, pbuf: pbuf}
		q.hand = q.handBuf[:0]
		q.e.boss = BNone // first draw is the full hand, even with The Serpent
		q.refill()
		q.e.boss = boss
		q.refreshBoss(true)
		dice := NewRNG(v.seed*5119 + uint64(k)*53 + 79)
		total := q.playBlind(&s, dice)
		cut := bossPenalty(boss, len(s.Jokers))
		if boss == BCrimson || boss == BCerulean || boss == BHook || boss == BSerpent || boss == BTooth || boss == BOx {
			cut = 0
		}
		margin := math.Log((1+total)/(1+need)) - cut
		f.margin += bound(margin, -2, 2)
		f.failure += logistic((.04 - margin) * 7)
	}
	f.margin /= float64(trials)
	f.failure /= float64(trials)
	return f
}

func (q *roller) playBlind(start *State, dice *RNG) float64 {
	total := 0.
	for q.hands > 0 && len(q.hand) > 0 {
		q.clearFish()
		q.e.left, q.e.disc, q.e.deckN = q.hands-1, q.disc, len(q.draw)
		c, score := q.e.fastBest(q.hand, q.cbuf)
		if c.n == 0 {
			break
		}
		rem := q.need - total
		var keep uint32
		if q.disc > 0 || c.n < 5 {
			q.pbuf = q.e.plans(q.hand, &q.dc, q.disc, &q.r, q.pbuf[:0])
			if len(q.pbuf) > 0 {
				p := q.pbuf[0]
				keep = p.keep
				if q.disc > 0 && score < rem && (p.val > score*1.06 || score*float64(q.hands) < rem && p.val > score*.81) {
					if idx := q.discardToward(p.keep); len(idx) > 0 {
						s := *start
						s.Hand = q.hand
						s.DiscUsed = start.DiscLeft - q.disc
						q.e = afterAction(&s, &q.e, &option{act: ADiscard, cards: idx})
						q.applyDiscard(idx)
						continue
					}
				}
			}
		}
		idx, _ := q.paddedPlay(c, keep, score)
		var move cand
		move.n = uint8(len(idx))
		copy(move.idx[:], idx)
		var played [5]Card
		var held [16]Card
		pl, he := move.split(q.hand, &played, &held)
		if q.e.boss == BHook {
			// Preview exactly the two removals applyPlay will make in
			// this simulated draw. This generator belongs to the bot.
			hook := *q.rng
			he = removeForHook(he, &hook)
		}
		var out Out
		points := q.e.previewPlay(pl, he, dice, &out)
		total += points
		if len(out.Js) == len(q.e.js) {
			q.e.js = out.Js
		}
		if !out.Zero {
			q.e.hands[out.Type].Level += out.LevelUp
			if q.e.boss == BArm && q.e.hands[out.Type].Level > 1 {
				q.e.hands[out.Type].Level--
			}
		}
		dna := q.e.dnaCopies(len(idx))
		q.e.played++
		q.e.money += int(out.Money)
		// Estimate full round capacity so a large margin is distinguishable
		// from a coin flip, including on blinds cleared in a single play.
		q.applyPlay(idx, 0, dna)
	}
	return total
}
