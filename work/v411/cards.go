package main

import "math/bits"

// Finding good plays quickly: instead of scoring all 218+ subsets of a hand, build the natural
// candidates for each poker hand from rank and suit counts, preferring the most valuable cards.

type cand struct {
	n    uint8
	idx  [5]uint8
	kind HandType
}

// cardPower is a rough worth of a card when it scores, used only to choose between equal roles.
func (e *Env) cardPower(c *Card) float64 {
	if c.Debuff {
		return -5
	}
	v := rankChips(c.Rank)
	if c.Enh == EStone {
		v = 50
	}
	v += float64(c.Bonus)
	switch c.Enh {
	case EBonus:
		v += 30
	case EMult:
		v += 40
	case EGlass:
		v += 150
	case ELucky:
		v += 45
	case EGold:
		v -= 3
	case ESteel:
		v -= 40
	}
	switch c.Ed {
	case EdFoil:
		v += 50
	case EdHolo:
		v += 90
	case EdPoly:
		v += 100
	}
	if e.hasPer {
		face := e.isFace(c)
		for k := range e.js {
			ek := e.eff[k]
			if ek < 0 {
				continue
			}
			j := &e.js[ek]
			if s, ok := suitedJoker(j.Kind); ok {
				if isSuit(c, s, e.fl.smeared) {
					switch j.Kind {
					case JBloodstone:
						v += 60
					case JArrowhead:
						v += 50
					case JOnyxAgate:
						v += 60
					case JRoughGem:
						v += 15
					default:
						v += 28
					}
				}
				continue
			}
			if c.Enh == EStone {
				continue
			}
			r := c.Rank
			switch j.Kind {
			case JAncient:
				if isSuit(c, j.T, e.fl.smeared) {
					v += 100
				}
			case JIdol:
				if r == j.T && isSuit(c, j.T2, e.fl.smeared) {
					v += 200
				}
			case JFibonacci:
				if r == 14 || r == 2 || r == 3 || r == 5 || r == 8 {
					v += 70
				}
			case JEvenSteven:
				if r <= 10 && r%2 == 0 {
					v += 38
				}
			case JOddTodd:
				if r == 14 || (r <= 9 && r%2 == 1) {
					v += 31
				}
			case JScholar:
				if r == 14 {
					v += 55
				}
			case JWalkieTalkie:
				if r == 10 || r == 4 {
					v += 45
				}
			case J8Ball:
				if r == 8 {
					v += 25
				}
			case JTriboulet:
				if r == 12 || r == 13 {
					v += 200
				}
			case JWee:
				if r == 2 {
					v += 30
				}
			case JScaryFace:
				if face {
					v += 30
				}
			case JSmiley:
				if face {
					v += 45
				}
			case JBusiness:
				if face {
					v += 10
				}
			case JPhotograph:
				if face {
					v += 40
				}
			}
		}
	}
	reps := 1.0
	if c.Seal == SRed {
		reps++
	}
	for k := range e.js {
		if ek := e.eff[k]; ek >= 0 {
			switch e.js[ek].Kind {
			case JHack:
				if c.Rank <= 5 && c.Enh != EStone {
					reps++
				}
			case JSockAndBuskin:
				if e.isFace(c) {
					reps++
				}
			}
		}
	}
	v *= reps
	if e.hasHeld && c.Enh != EStone { // cards worth more in hand
		for k := range e.js {
			if ek := e.eff[k]; ek >= 0 {
				if e.js[ek].Kind == JBaron && c.Rank == 13 || e.js[ek].Kind == JShootTheMoon && c.Rank == 12 {
					v -= 90
				}
			}
		}
	}
	return v
}

// gen lists candidate plays for a hand of up to 16 cards. Face-down cards are never chosen.
func (e *Env) gen(hand []Card, out []cand) []cand {
	n := len(hand)
	if n > 16 {
		n = 16
	}
	var required [5]uint8
	countRequired := 0
	if e.boss == BCerulean {
		for i := range hand {
			if hand[i].Forced && countRequired < len(required) {
				required[countRequired] = uint8(i)
				countRequired++
			}
		}
	}
	var pow [16]float64
	var order [16]uint8
	m := 0
	for i := 0; i < n; i++ {
		if hand[i].Down {
			continue
		}
		pow[i] = e.cardPower(&hand[i])
		k := m
		for k > 0 && pow[order[k-1]] < pow[i] {
			order[k] = order[k-1]
			k--
		}
		order[k] = uint8(i)
		m++
	}
	if m == 0 {
		return out
	}
	var rk [15]uint16
	var rn [15]uint8
	var rl [15][5]uint8
	var stones [5]uint8
	ns := uint8(0)
	for _, i := range order[:m] {
		c := &hand[i]
		if c.Enh == EStone {
			if ns < 5 {
				stones[ns] = i
				ns++
			}
			continue
		}
		r := c.Rank
		rk[r] |= 1 << i
		if rn[r] < 5 {
			rl[r][rn[r]] = i
			rn[r]++
		}
	}
	add := func(kind HandType, parts ...[]uint8) {
		var c cand
		c.kind = kind
		for _, p := range parts {
			for _, i := range p {
				if c.n < 5 {
					c.idx[c.n] = i
					c.n++
				}
			}
		}
		for k := uint8(0); k < ns && c.n < 5; k++ { // stone cards always score
			c.idx[c.n] = stones[k]
			c.n++
		}
		if e.boss == BPsychic && c.n < 5 && m >= 5 {
			var used, ranks uint32
			for _, x := range c.idx[:c.n] {
				used |= 1 << x
				ranks |= 1 << hand[x].Rank
			}
			// Fill with distinct low kickers first. A naked pair or trips
			// cannot score against the Psychic, but five cards can.
			for pass := 0; pass < 2 && c.n < 5; pass++ {
				for z := m - 1; z >= 0 && c.n < 5; z-- {
					x := order[z]
					if used&(1<<x) != 0 || (pass == 0 && ranks&(1<<hand[x].Rank) != 0) {
						continue
					}
					c.idx[c.n] = x
					c.n++
					used |= 1 << x
					ranks |= 1 << hand[x].Rank
				}
			}
		}
		for _, x := range required[:countRequired] {
			includeForced(&c, hand, x)
		}
		out = append(out, c)
	}
	sum := func(r int, k uint8) float64 {
		t := 0.0
		for i := uint8(0); i < k; i++ {
			t += pow[rl[r][i]]
		}
		return t
	}
	// add already appends every stone. Passing a stone as the high card
	// would count the exact same physical card twice.
	if ns > 0 {
		add(HighCard)
	}
	for i, x := range order[:m] {
		if hand[x].Enh != EStone {
			add(HighCard, order[i:i+1])
			break
		}
	}
	groups := func() {
		var pairs, trips [2]int
		quad, five := 0, 0
		for r := 14; r >= 2; r-- {
			if rn[r] >= 2 {
				v := sum(r, 2)
				if pairs[0] == 0 || v > sum(pairs[0], 2) {
					pairs[1] = pairs[0]
					pairs[0] = r
				} else if pairs[1] == 0 || v > sum(pairs[1], 2) {
					pairs[1] = r
				}
			}
			if rn[r] >= 3 {
				if trips[0] == 0 || sum(r, 3) > sum(trips[0], 3) {
					trips[1] = trips[0]
					trips[0] = r
				} else if trips[1] == 0 {
					trips[1] = r
				}
			}
			if rn[r] >= 4 && (quad == 0 || sum(r, 4) > sum(quad, 4)) {
				quad = r
			}
			if rn[r] >= 5 && (five == 0 || sum(r, 5) > sum(five, 5)) {
				five = r
			}
		}
		if five > 0 {
			add(FiveKind, rl[five][:5])
		}
		if quad > 0 {
			add(Quads, rl[quad][:4])
		}
		if t := trips[0]; t > 0 {
			add(Trips, rl[t][:3])
			p := pairs[0]
			if p == t {
				p = pairs[1]
			}
			if p > 0 {
				add(FullHouse, rl[t][:3], rl[p][:2])
			}
		}
		if pairs[0] > 0 {
			add(Pair, rl[pairs[0]][:2])
			if pairs[1] > 0 {
				add(TwoPair, rl[pairs[0]][:2], rl[pairs[1]][:2])
			}
		}
	}
	groups()
	need := 5
	if e.fl.four {
		need = 4
	}
	if m < need {
		return out
	}
	straight := func(mask uint16) {
		// mask limits the usable cards; windows high to low, keep the best two
		var pres uint32
		var pickc [15]uint8
		for r := 2; r <= 14; r++ {
			for k := uint8(0); k < rn[r]; k++ {
				if mask&(1<<rl[r][k]) != 0 {
					pres |= 1 << r
					pickc[r] = rl[r][k]
					break
				}
			}
		}
		if pres&(1<<14) != 0 {
			pres |= 2
			pickc[1] = pickc[14]
		}
		if bits.OnesCount32(pres&^2) < need {
			return
		}
		found := 0
		for hi := 14; hi >= need-0 && found < 2; hi-- {
			if hi < need || pres&(1<<hi) == 0 {
				continue
			}
			var buf [5]uint8
			k, r, gap := 0, hi, false
			for r >= 1 && k < 5 {
				if pres&(1<<r) != 0 {
					if r == 1 && hi == 14 {
						break
					}
					buf[k] = pickc[r]
					k++
					gap = false
				} else if e.fl.shortcut && !gap {
					gap = true
				} else {
					break
				}
				r--
			}
			if k >= need {
				add(Straight, buf[:k])
				found++
			}
		}
	}
	for s := Suit(0); s < 4; s++ {
		if e.fl.smeared && s >= 2 {
			break
		}
		var f [16]uint8
		k := 0
		var mask uint16
		for _, i := range order[:m] {
			if flushSuit(&hand[i], s, e.fl.smeared) {
				f[k] = i
				k++
				mask |= 1 << i
			}
		}
		if k < need {
			continue
		}
		q := k
		if q > 5 {
			q = 5
		}
		add(Flush, f[:q])
		if k >= 5 {
			straight(mask)
			// flush house / flush five: regroup inside the suit
			srn, srl := rn, rl
			for r := 2; r <= 14; r++ {
				w := uint8(0)
				for z := uint8(0); z < srn[r]; z++ {
					if mask&(1<<srl[r][z]) != 0 {
						rl[r][w] = srl[r][z]
						w++
					}
				}
				rn[r] = w
			}
			var t, p int
			for r := 14; r >= 2; r-- {
				if rn[r] >= 5 {
					add(FlushFive, rl[r][:5])
				}
				if rn[r] >= 3 && t == 0 {
					t = r
				} else if rn[r] >= 2 && p == 0 {
					p = r
				}
			}
			if t > 0 && p > 0 {
				add(FlushHouse, rl[t][:3], rl[p][:2])
			}
			rn, rl = srn, srl
		}
	}
	straight(0xffff)
	return out
}

// split fills played and held from a candidate.
func (c *cand) split(hand []Card, p *[5]Card, h *[16]Card) ([]Card, []Card) {
	var m uint32
	for i := uint8(0); i < c.n; i++ {
		p[i] = hand[c.idx[i]]
		m |= 1 << c.idx[i]
	}
	k := 0
	for i := range hand {
		if m&(1<<i) == 0 && k < 16 {
			h[k] = hand[i]
			k++
		}
	}
	return p[:c.n], h[:k]
}

// fastBest returns the best candidate play and its expected score.
func (e *Env) fastBest(hand []Card, buf []cand) (cand, float64) {
	cs := e.gen(hand, buf[:0])
	var best cand
	bs := -1.0
	var p [5]Card
	var h [16]Card
	for i := range cs {
		pl, he := cs[i].split(hand, &p, &h)
		if s := e.previewPlay(pl, he, nil, nil); s > bs {
			bs, best = s, cs[i]
		}
	}
	return best, bs
}
