package main

import (
	"math"
	"math/bits"
)

// Drawing odds and discard plans.

type counts struct {
	n    int
	rank [15]int8
	suit [4]int8
	wild int8
}

func countCards(cs []Card) (c counts) {
	for i := range cs {
		c.add(&cs[i], 1)
	}
	return
}
func (c *counts) add(x *Card, d int8) {
	c.n += int(d)
	if x.Enh == EStone {
		return
	}
	c.rank[x.Rank] += d
	if x.Enh == EWild && !x.Debuff {
		c.wild += d
		for s := range c.suit {
			c.suit[s] += d
		}
		return
	}
	c.suit[x.Suit] += d
}

// atLeast is the hypergeometric chance of drawing m or more of k good cards in n draws from N.
func atLeast(m, k, n, N int) float64 {
	if m <= 0 {
		return 1
	}
	if n > N {
		n = N
	}
	if k < m || n < m {
		return 0
	}
	// With too few misses in the deck at least one hit is certain, but
	// the requested second or third hit need not be certain. Switch to
	// the equivalent count of misses in the undrawn cards.
	k = min(k, N)
	if m > k {
		return 0
	}
	if n > N-k {
		if m <= k+n-N {
			return 1
		}
		return atLeast(m-(k+n-N), N-k, N-n, N)
	}
	p := 1.
	for i := 0; i < n; i++ {
		p *= float64(N-k-i) / float64(N-i)
	}
	below := p
	for j := 1; j < m; j++ {
		p *= float64(k-j+1) / float64(j) * float64(n-j+1) / float64(N-k-n+j)
		below += p
	}
	return math.Max(0, 1-below)
}

type plan struct {
	keep uint32
	val  float64
	kind HandType
}

// refs are typical scores of each poker hand with the current Jokers and levels.
type refs [NumHands]float64

var refCards = [NumHands][]Card{
	HighCard:      {{Rank: 12, Suit: 0}},
	Pair:          {{Rank: 9, Suit: 0}, {Rank: 9, Suit: 1}},
	TwoPair:       {{Rank: 11, Suit: 0}, {Rank: 11, Suit: 1}, {Rank: 7, Suit: 2}, {Rank: 7, Suit: 3}},
	Trips:         {{Rank: 9, Suit: 0}, {Rank: 9, Suit: 1}, {Rank: 9, Suit: 2}},
	Straight:      {{Rank: 6, Suit: 0}, {Rank: 7, Suit: 1}, {Rank: 8, Suit: 2}, {Rank: 9, Suit: 3}, {Rank: 10, Suit: 0}},
	Flush:         {{Rank: 4, Suit: 1}, {Rank: 6, Suit: 1}, {Rank: 9, Suit: 1}, {Rank: 11, Suit: 1}, {Rank: 14, Suit: 1}},
	FullHouse:     {{Rank: 9, Suit: 0}, {Rank: 9, Suit: 1}, {Rank: 9, Suit: 2}, {Rank: 11, Suit: 0}, {Rank: 11, Suit: 1}},
	Quads:         {{Rank: 9, Suit: 0}, {Rank: 9, Suit: 1}, {Rank: 9, Suit: 2}, {Rank: 9, Suit: 3}},
	StraightFlush: {{Rank: 6, Suit: 1}, {Rank: 7, Suit: 1}, {Rank: 8, Suit: 1}, {Rank: 9, Suit: 1}, {Rank: 10, Suit: 1}},
	FiveKind:      {{Rank: 9, Suit: 0}, {Rank: 9, Suit: 1}, {Rank: 9, Suit: 2}, {Rank: 9, Suit: 3}, {Rank: 9, Suit: 0}},
	FlushHouse:    {{Rank: 9, Suit: 1}, {Rank: 9, Suit: 1}, {Rank: 9, Suit: 1}, {Rank: 11, Suit: 1}, {Rank: 11, Suit: 1}},
	FlushFive:     {{Rank: 9, Suit: 1}, {Rank: 9, Suit: 1}, {Rank: 9, Suit: 1}, {Rank: 9, Suit: 1}, {Rank: 9, Suit: 1}},
}
var refHeld = []Card{{Rank: 13, Suit: 1}, {Rank: 8, Suit: 0}, {Rank: 5, Suit: 2}}

func (e *Env) makeRefs() (r refs) {
	for t := range r {
		r[t] = e.Score(refCards[t], refHeld, nil, nil)
	}
	return
}

// holdWorth marks cards that pay while held (Steel, Baron kings and so on).
func (e *Env) holdWorth(c *Card) bool {
	if c.Debuff || c.Down {
		return false
	}
	if c.Enh == ESteel {
		return true
	}
	if !e.hasHeld {
		return false
	}
	for k := range e.js {
		if ek := e.eff[k]; ek >= 0 {
			if e.js[ek].Kind == JBaron && c.Rank == 13 || e.js[ek].Kind == JShootTheMoon && c.Rank == 12 {
				return true
			}
		}
	}
	return false
}

// plans lists what to keep before a discard, with a rough value of each, best first.
func (e *Env) plans(hand []Card, dc *counts, disc int, r *refs, out []plan) []plan {
	n := len(hand)
	if n > 16 {
		n = 16
	}
	N := dc.n
	var hold uint32
	var pow [16]float64
	var rk [15]uint32
	var rn [15]int
	for i := 0; i < n; i++ {
		c := &hand[i]
		if c.Down {
			pow[i] = 6
			continue
		}
		pow[i] = e.cardPower(c)
		if e.holdWorth(c) {
			hold |= 1 << i
		}
		if c.Enh == EStone {
			continue
		}
		rk[c.Rank] |= 1 << i
		rn[c.Rank]++
	}
	draws := func(keep uint32) int {
		k := n - bits.OnesCount32(keep&(1<<n-1))
		if k > 5 {
			k = 5
		}
		if disc > 1 {
			k += int(0.7 * float64(k*(disc-1)))
		}
		return k
	}
	push := func(keep uint32, v float64, kind HandType) {
		keep |= hold
		if draws(keep) == 0 {
			return
		}
		for i := range out {
			if out[i].keep == keep {
				if v > out[i].val {
					out[i].val = v
					out[i].kind = kind
				}
				return
			}
		}
		out = append(out, plan{keep, v, kind})
	}
	// best rank groups
	var g [2]int
	var value [15]float64
	value[0] = -1
	for x := 2; x <= 14; x++ {
		if rk[x] == 0 {
			continue
		}
		p := 0.
		for m := rk[x]; m != 0; m &= m - 1 {
			p += pow[bits.TrailingZeros32(m)]
		}
		value[x] = float64(rn[x])*1000 + p + 8*float64(dc.rank[x])
	}
	val := func(x int) float64 { return value[x] }
	for x := 2; x <= 14; x++ {
		if rn[x] == 0 {
			continue
		}
		if val(x) > val(g[0]) {
			g[1], g[0] = g[0], x
		} else if val(x) > val(g[1]) {
			g[1] = x
		}
	}
	pairVal := func(x int, keep uint32) float64 {
		if x == 0 {
			return r[HighCard]
		}
		k := draws(keep)
		left := int(dc.rank[x])
		up1 := atLeast(1, left, k, N)
		up2 := atLeast(2, left, k, N)
		switch rn[x] {
		case 1:
			return r[HighCard] + (r[Pair]-r[HighCard])*math.Min(1, up1+0.25*math.Min(4, float64(k)/2.5)/2) + (r[Trips]-r[Pair])*up2
		case 2:
			two := math.Min(0.75, 0.07*float64(k))
			v := r[Pair] + (r[Trips]-r[Pair])*up1 + (r[Quads]-r[Trips])*up2
			alt := r[TwoPair]*two + r[Pair]*(1-two)
			full := up1 * two * 0.8
			return math.Max(v, alt) + math.Max(0, r[FullHouse]-math.Max(r[Trips], r[TwoPair]))*full
		case 3:
			pr := math.Min(0.8, 0.075*float64(k))
			v := r[Trips] + (r[Quads]-r[Trips])*up1
			if r[FullHouse] > r[Trips] {
				v += (r[FullHouse] - r[Trips]) * pr * (1 - up1)
			}
			return v
		}
		return r[Quads] + (r[FiveKind]-r[Quads])*up1
	}
	if g[0] > 0 {
		a := rk[g[0]]
		push(a, pairVal(g[0], a|hold), Trips)
		if g[1] > 0 && rn[g[1]] >= 2 {
			b := a | rk[g[1]]
			k := draws(b | hold)
			up := atLeast(1, int(dc.rank[g[0]]+dc.rank[g[1]]), k, N)
			base := r[TwoPair]
			top := r[FullHouse]
			if rn[g[0]] >= 3 {
				base, top = r[FullHouse], r[Quads]
				up = atLeast(1, int(dc.rank[g[0]]), k, N)
			}
			push(b, base+math.Max(0, top-base)*up, FullHouse)
		} else if g[1] > 0 && rn[g[0]] < 4 {
			b := a | rk[g[1]]
			push(b, pairVal(g[0], b|hold)*0.97, Trips)
		}
	}
	// flush draws
	need := 5
	if e.fl.four {
		need = 4
	}
	for s := Suit(0); s < 4; s++ {
		if e.fl.smeared && s >= 2 {
			break
		}
		var m uint32
		k := 0
		for i := 0; i < n; i++ {
			if !hand[i].Down && flushSuit(&hand[i], s, e.fl.smeared) {
				m |= 1 << i
				k++
			}
		}
		if k < 2 {
			continue
		}
		left := int(dc.suit[s])
		if e.fl.smeared {
			left += int(dc.suit[s+2] - dc.wild)
		}
		if k >= need {
			// already a flush: improving means better cards in it
			push(m, r[Flush]*1.02, Flush)
			continue
		}
		p := atLeast(need-k, left, draws(m|hold), N)
		push(m, p*r[Flush]+(1-p)*r[HighCard]*1.3, Flush)
	}
	// straight draws
	if r[Straight] > 0 {
		// Adjacent windows can have the very same four cards in hand.
		// Either end completes that straight and both ranks count as outs.
		var previous uint32
		prevOut := 0
		for lo := 1; lo <= 14-need+1; lo++ {
			var m uint32
			k := 0
			miss := [5]int{}
			nm := 0
			for q := lo; q < lo+need; q++ {
				x := q
				if q == 1 {
					x = 14
				}
				best := -1
				for b := rk[x]; b != 0; b &= b - 1 {
					i := bits.TrailingZeros32(b)
					if best < 0 || pow[i] > pow[best] {
						best = i
					}
				}
				if best >= 0 {
					m |= 1 << best
					k++
				} else {
					miss[nm] = int(dc.rank[x])
					nm++
				}
			}
			if nm > 2 && !(nm == 3 && disc >= 3) {
				continue
			}
			d := draws(m | hold)
			if nm == 1 {
				outs := miss[0]
				if m == previous {
					miss[0] += prevOut
				}
				previous, prevOut = m, outs
			}
			p := completeRanks(miss[:nm], d, N)
			push(m, p*r[Straight]+(1-p)*r[HighCard]*1.3, Straight)
		}
	}
	// nothing worth keeping
	push(0, r[Pair]*0.8+r[HighCard]*0.2, Pair)
	for i := 1; i < len(out); i++ { // insertion sort
		for k := i; k > 0 && out[k].val > out[k-1].val; k-- {
			out[k], out[k-1] = out[k-1], out[k]
		}
	}
	return out
}

// throwAway picks up to 5 cards outside keep, weakest first.
func (e *Env) throwAway(hand []Card, keep uint32) []int {
	var idx [5]int
	var pw [5]float64
	n := 0
	for i := range hand {
		if i >= 32 || keep&(1<<i) != 0 {
			continue
		}
		p := 6.
		if !hand[i].Down {
			p = e.cardPower(&hand[i])
			if hand[i].Seal == SPurple {
				p -= 60
			}
		}
		k := n
		if n < 5 {
			n++
		} else {
			if p >= pw[4] {
				continue
			}
			k = 4
		}
		for k > 0 && pw[k-1] > p {
			idx[k], pw[k] = idx[k-1], pw[k-1]
			k--
		}
		idx[k], pw[k] = i, p
	}
	return idx[:n]
}

// ---------------------------------------------------------------- rollouts

type roller struct {
	newBacks int
	e        Env
	hand     []Card
	draw     []Card
	dc       counts
	need     float64
	hands    int
	disc     int
	size     int
	r        refs
	cbuf     []cand
	pbuf     []plan
	rng      *RNG
	handBuf  [20]Card
	drawBuf  []Card
}

func (q *roller) drawOne() (Card, bool) {
	n := len(q.draw)
	if n == 0 {
		return Card{}, false
	}
	i := q.rng.N(n)
	c := q.draw[i]
	q.draw[i] = q.draw[n-1]
	q.draw = q.draw[:n-1]
	q.dc.add(&c, -1)
	return c, true
}

func (q *roller) remove(mask uint32) {
	k := 0
	for i := range q.hand {
		if mask&(1<<i) == 0 {
			q.hand[k] = q.hand[i]
			k++
		}
	}
	q.hand = q.hand[:k]
}

func (q *roller) refill() {
	n := q.size - len(q.hand)
	if q.e.boss == BSerpent {
		n = 3
	}
	for ; n > 0 && len(q.hand) < 16; n-- {
		c, ok := q.drawOne()
		if !ok {
			break
		}
		q.hand = append(q.hand, c)
	}
}

// applyPlay scores a play inside the rollout and redraws.
func (q *roller) applyPlay(idx []uint8, sc float64, dna int) {
	q.need -= sc
	q.hands--
	var m uint32
	var pl [5]Card
	for i, x := range idx {
		m |= 1 << x
		pl[i] = q.hand[x]
	}
	ht, _, _ := classify(pl[:len(idx)], q.e.fl)
	q.e.hands[ht].Played++
	q.e.hands[ht].PlayedRound++
	q.lockAfter(ht)
	q.remove(m)
	if q.e.boss == BHook {
		for k := 0; k < 2 && len(q.hand) > 0; k++ {
			q.remove(1 << q.rng.N(len(q.hand)))
		}
	}
	q.holdDNA(pl[0], dna)
	q.e.first = false
	q.newBacks = 0
	if q.need > 0 && q.hands > 0 {
		before := len(q.hand)
		q.refill()
		q.refreshBoss(true)
		if q.e.boss == BFish {
			q.newBacks = len(q.hand) - before
		}
	}
}

func (q *roller) applyDiscard(idx []int) {
	var m uint32
	for _, x := range idx {
		m |= 1 << x
	}
	q.disc--
	q.remove(m)
	q.refill()
	q.refreshBoss(false)
}

// finish plays the round out with a quick greedy policy. It returns hands left, or -1 on a loss.
func (q *roller) finish() int {
	for q.need > 0 {
		if q.hands <= 0 || len(q.hand) == 0 {
			return -1
		}
		q.clearFish()
		q.e.left, q.e.disc, q.e.deckN = q.hands-1, q.disc, len(q.draw)
		best, sc := q.e.fastBest(q.hand, q.cbuf)
		if sc >= q.need {
			return q.hands - 1
		}
		var pl []plan
		if q.disc > 0 || best.n < 5 {
			q.pbuf = q.e.plans(q.hand, &q.dc, q.disc, &q.r, q.pbuf[:0])
			pl = q.pbuf
		}
		if q.disc > 0 && len(pl) > 0 {
			pace := sc * float64(q.hands)
			if pl[0].val > sc*1.05 || (pace < q.need && pl[0].val > sc*0.8) {
				if t := q.discardToward(pl[0].keep); len(t) > 0 {
					q.applyDiscard(t)
					continue
				}
			}
		}
		var keep uint32
		if len(pl) > 0 {
			keep = pl[0].keep
		}
		idx, sc := q.paddedPlay(best, keep, sc)
		// The next simulated play is no longer the first of the blind.
		dna := q.e.dnaCopies(len(idx))
		q.e.dnaGrowth(dna)
		q.e.played++
		q.applyPlay(idx, sc, dna)
	}
	return q.hands
}

// pad adds unscored junk to a play so that more new cards are drawn.
func (e *Env) pad(hand []Card, c cand, keep uint32) []uint8 {
	idx := append(make([]uint8, 0, 5), c.idx[:c.n]...)
	lim := 5
	for k := range e.js {
		if ek := e.eff[k]; ek >= 0 {
			switch e.js[ek].Kind {
			case JHalf:
				lim = 3
			case JSquare:
				if lim > 4 {
					lim = 4
				}
			}
		}
	}
	if e.boss == BPsychic {
		lim = 5
	}
	if len(idx) >= lim {
		return idx
	}
	m := keep
	for _, x := range idx {
		m |= 1 << x
	}
	for _, t := range e.throwAway(hand, m) {
		if len(idx) >= lim {
			break
		}
		idx = append(idx, uint8(t))
	}
	return idx
}

// A straight missing two specific ranks requires both of them. The events
// are not independent because a dealt card cannot fill two different ranks.
func completeRanks(missing []int, draws, total int) float64 {
	if len(missing) == 0 {
		return 1
	}
	if draws < len(missing) {
		return 0
	}
	for _, n := range missing {
		if n <= 0 {
			return 0
		}
	}
	if len(missing) == 1 {
		return atLeast(1, missing[0], draws, total)
	}
	p := 0.
	for mask := 1; mask < 1<<len(missing); mask++ {
		n := 0
		for b := mask; b != 0; b &= b - 1 {
			n += missing[bits.TrailingZeros(uint(b))]
		}
		v := atLeast(1, n, draws, total)
		if bits.OnesCount(uint(mask))%2 == 0 {
			p -= v
		} else {
			p += v
		}
	}
	return bound(p, 0, 1)
}

// Check padding against the real score. With The Mouth or The Eye, adding
// a single extra rank can invalidate the entire play. An incidental pair can
// also break a high-card build. Never assume junk is harmless.
func (q *roller) paddedPlay(best cand, keep uint32, score float64) ([]uint8, float64) {
	idx := q.e.pad(q.hand, best, keep)
	if len(idx) == int(best.n) {
		return idx, score
	}
	var extra cand
	extra.n = uint8(len(idx))
	copy(extra.idx[:], idx)
	var h [16]Card
	var p [5]Card
	pl, held := extra.split(q.hand, &p, &h)
	v := q.e.previewPlay(pl, held, nil, nil)
	if v < score*.98 {
		return best.idx[:best.n], score
	}
	return idx, v
}
