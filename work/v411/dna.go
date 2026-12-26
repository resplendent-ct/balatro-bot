package main

// DNA creates its copies before a single-card opening hand scores. The
// simulator already inserts them in Sim.play, so only decision previews
// and the live score check should call previewPlay instead of raw Score.
func (e *Env) dnaCopies(played int) int {
	if !e.first || played != 1 {
		return 0
	}
	n := 0
	for _, k := range e.eff {
		if k >= 0 && e.js[k].Kind == JDna {
			n++
		}
	}
	return n
}

// Rollout Envs share their original joker slice. Copy it only if a counter
// will change. A Blueprint copying Hologram reads the same updated counter.
func (e *Env) dnaGrowth(n int) {
	if n <= 0 {
		return
	}
	private := false
	for i, j := range e.js {
		if j.Kind == JHologram && !j.Debuff {
			if !private {
				e.js = append([]Joker(nil), e.js...)
				private = true
			}
			e.js[i].N += .25 * float64(n)
		}
	}
}
func (e *Env) previewPlay(played, held []Card, rng *RNG, out *Out) float64 {
	n := e.dnaCopies(len(played))
	if n == 0 {
		return e.Score(played, held, rng, out)
	}
	x := *e
	x.dnaGrowth(n)
	keep := make([]Card, len(held), len(held)+n)
	copy(keep, held)
	c := played[0]
	c.Down, c.Forced = false, false
	for i := 0; i < n; i++ {
		keep = append(keep, c)
	}
	return x.Score(played, keep, rng, out)
}

// Sim.play keeps the generated cards in hand. Leave correspondingly fewer
// empty slots for the refill. A copied card never comes out of the draw pile.
func (q *roller) holdDNA(c Card, n int) {
	if n <= 0 {
		return
	}
	c.Down, c.Forced = false, false
	q.e.short -= n
	if c.Enh != ENone {
		q.e.enhs += n
	}
	if c.Enh == ESteel {
		q.e.steels += n
	}
	if c.Enh == EStone {
		q.e.stones += n
	}
	// The fast hand generator represents up to 16 positions.
	for i := 0; i < n && len(q.hand) < 16; i++ {
		q.hand = append(q.hand, c)
	}
}
