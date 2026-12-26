package main

import (
	"fmt"
	"math"
	"sort"
)

// SearchBot decides by exact scoring, drawing odds and simulated rounds.
type SearchBot struct {
	P                   Params
	rng                 *RNG
	n                   uint64
	queue               []Action
	Explain             func(string)
	ordered             string // Joker line-up already arranged
	kinds               kindGain
	ev                  *Eval
	evRound             int
	skipRound, skipAnte int
	skippedSmall        bool

	gainRound, gainJ int // the build that deckGain last measured
	gainHash         uint64
	gainBase         build
}

func NewSearchBot(p Params, seed uint64) *SearchBot {
	return &SearchBot{P: p, rng: NewRNG(seed ^ 0xABCDEF)}
}
func (b *SearchBot) Name() string { return "search" }

func (b *SearchBot) say(f string, a ...any) {
	if b.Explain != nil {
		b.Explain(fmt.Sprintf(f, a...))
	}
}

func (b *SearchBot) Act(s *State) Action {
	b.n++
	if len(b.queue) > 0 {
		a := b.queue[0]
		b.queue = b.queue[1:]
		if b.validContinuation(s, a) {
			return a
		}
	}
	if b.P.Style == 3 && s.Phase == PhBlind {
		return b.pickBlind(s)
	}
	if b.P.Style == 1 {
		switch s.Phase {
		case PhShop, PhPack:
			return b.market(s)
		case PhBlind:
			return b.pickBlind(s)
		}
	}
	switch s.Phase {
	case PhBlind:
		return b.actBlind(s)
	case PhHand:
		if b.P.Fog > 0 {
			s = publicInventory(s)
		}
		a := b.actHand(s)
		if a.Kind == APlay || a.Kind == ADiscard {
			a.Cards = requireMarked(s.Hand, a.Cards)
		}
		if b.P.Copy > 0 {
			if o, ok := s.rewardOrder(a); ok {
				b.queue = append(b.queue, a)
				b.ordered = ""
				return Action{Kind: AOrder, Cards: o, Why: "copy triggered ability"}
			}
		}
		if a.Kind == APlay && !s.JHidden && !faceDown(s, a.Cards) {
			if o, ok := b.lineUp(s, a.Cards); ok {
				b.queue = append(b.queue, a)
				b.ordered = ""
				return Action{Kind: AOrder, Cards: o, Why: "best order for this hand"}
			}
		}
		return a
	case PhPack:
		return b.actPack(s)
	case PhShop:
		return b.actShop(s)
	}
	return Action{Kind: ACashOut}
}

func (b *SearchBot) actBlind(s *State) Action {
	if a, ok := b.arrange(s, true); ok {
		return a
	}
	if b.P.Skip > 0 && s.Blind < 2 && s.Tags[s.Blind] != TagNone {
		x := b.newShopEval(s)
		t := *s
		t.Blind++
		t.Skips++
		y := &shopEval{b: b, s: &t, h: x.h, v: x.v, usd: x.usd}
		y.base, y.bd = y.v.Value(&t, y.h)
		g := y.base - x.base + b.P.Skip*y.gainTag(s.Tags[s.Blind])
		b.say("      skip for %-26s %+.3f", tagNames[s.Tags[s.Blind]], g)
		if g > 0.05 {
			return Action{Kind: ASkipBlind, Why: "skip for " + tagNames[s.Tags[s.Blind]]}
		}
	}
	return Action{Kind: ASelect}
}

// arrange puts the Jokers in scoring order when they are not already.
func (b *SearchBot) arrange(s *State, blind bool) (Action, bool) {
	if len(s.Jokers) < 2 || s.JHidden {
		return Action{}, false
	}
	o := bestOrder(s.Jokers)
	if blind && b.P.Copy > 0 {
		o = s.roundOrder(o)
	}
	// Ceremonial Dagger eats its right neighbour: feed it junk or nothing
	for x, i := range o {
		if s.Jokers[i].Kind == JCeremonial {
			o = append(append(append([]int(nil), o[:x]...), o[x+1:]...), i)
			break
		}
	}
	if !changedOrder(o) {
		return Action{}, false
	}
	// skip when the order is only cosmetically different
	key := ""
	for _, k := range o {
		key += fmt.Sprint(s.Jokers[k].ID, ",")
	}
	if b.ordered == key {
		return Action{}, false
	}
	b.ordered = key
	return Action{Kind: AOrder, Cards: o, Why: "scoring order"}, true
}

// lineUp tries every order of the Jokers for the hand about to be played.
func (b *SearchBot) lineUp(s *State, cards []int) ([]int, bool) {
	n := len(s.Jokers)
	if n < 2 || n > 7 {
		return nil, false
	}
	pl, held := s.take(cards)
	env := s.NewEnv(s.HandsLeft-1, s.DiscLeft)
	now := env.previewPlay(pl, held, nil, nil)
	if now >= s.Need-s.Chips && !randomEnv(env, pl) {
		return nil, false // already enough
	}
	perm, best := make([]int, n), []int(nil)
	js := make([]Joker, n)
	for i := range perm {
		perm[i] = i
	}
	top := now * 1.005
	// Even a sub-percent gain matters when it crosses the actual target.
	if remaining := s.Need - s.Chips; now < remaining && top >= remaining {
		top = now
	}
	var rec func(k int)
	rec = func(k int) {
		if k == n {
			for i, x := range perm {
				js[i] = s.Jokers[x]
			}
			env.setJokers(js)
			if v := env.previewPlay(pl, held, nil, nil); v > top {
				top = v
				best = append(best[:0], perm...)
			}
			return
		}
		for i := k; i < n; i++ {
			perm[k], perm[i] = perm[i], perm[k]
			rec(k + 1)
			perm[k], perm[i] = perm[i], perm[k]
		}
	}
	rec(0)
	return best, best != nil
}

// ---------------------------------------------------------------- playing a round

type option struct {
	act    ActKind
	cards  []int // hand positions
	score  float64
	kind   HandType
	sum    float64
	n      int
	clears int
	why    string
}

func (b *SearchBot) actHand(s *State) Action {
	if a, ok := b.arrange(s, false); ok {
		return a
	}
	if s.boss() != BNone && !s.JHidden {
		for i := range s.Jokers {
			if s.Jokers[i].Kind == JLuchador && s.Chips == 0 && !s.Jokers[i].Eternal && !s.Jokers[i].Debuff && len(s.Hand) > 0 {
				return Action{Kind: ASellJoker, Idx: i, Why: "turn the boss off"}
			}
		}
		if s.boss() == BVerdant && len(s.Jokers) > 0 {
			if i := b.weakest(s); i >= 0 {
				return Action{Kind: ASellJoker, Idx: i, Why: "Verdant Leaf"}
			}
		}
	}
	if a, ok := b.useInHand(s); ok {
		return a
	}
	need := s.Need - s.Chips
	env := s.NewEnv(s.HandsLeft-1, s.DiscLeft)
	plays := b.allPlays(s, env)
	if b.P.Tactical > 0 {
		b.fineOrder(s, env, plays)
	}
	forced := -1
	for i := range s.Hand {
		if s.Hand[i].Forced {
			forced = i
		}
	}
	// a hand that surely wins the round
	var win *option
	bestV := -1e20
	main := engineHand(s)
	for i := range plays {
		o := &plays[i]
		if o.score < need {
			continue
		}
		if b.sureWin(s, env, o, need) < 0.98 {
			continue
		}
		v := 0.
		if b.P.Farm > 0 {
			v = s.playValue(env, o, main, true) - .02*float64(len(o.cards)) + 1e-9*math.Min(o.score, 1e8)
		} else {
			v = b.winValue(s, env, o)
		}
		if v > bestV {
			bestV, win = v, o
		}
	}
	if win != nil {
		if b.P.Farm > 0 {
			if a, ok := b.harvest(s, env, win, plays, need); ok {
				return a
			}
		} else if a, ok := b.milk(s, env, win, need); ok {
			return a
		}
		return b.playAction(s, env, win.cards, "wins the round")
	}
	if a, ok := b.orderToWin(s, plays, need); ok {
		return a
	}
	opts := b.options(s, env, plays, forced)
	opts = lastChance(s, env, opts, need)
	if len(opts) == 0 { // everything is hidden: throw or play the first cards
		k := len(s.Hand)
		if k > 5 {
			k = 5
		}
		idx := make([]int, k)
		for i := range idx {
			idx[i] = i
		}
		if forced >= k {
			idx[0] = forced
		}
		if s.DiscLeft > 0 {
			return Action{Kind: ADiscard, Cards: idx}
		}
		return Action{Kind: APlay, Cards: idx}
	}
	best := b.rollouts(s, env, opts, need)
	if best.act == APlay && faceDown(s, best.cards) {
		return Action{Kind: APlay, Cards: best.cards, Why: best.why}
	}
	if best.act == APlay {
		return b.playAction(s, env, best.cards, best.why)
	}
	return Action{Kind: ADiscard, Cards: best.cards, Why: best.why}
}

// allPlays scores every subset of the visible hand exactly and keeps the best few per hand type.
func (b *SearchBot) allPlays(s *State, env *Env) []option {
	n := len(s.Hand)
	var vis []int
	for i := 0; i < n; i++ {
		if !s.Hand[i].Down {
			vis = append(vis, i)
		}
	}
	if len(vis) > 13 { // keep the enumeration small with huge hands
		sort.Slice(vis, func(a, c int) bool {
			x, y := &s.Hand[vis[a]], &s.Hand[vis[c]]
			if x.Forced != y.Forced {
				return x.Forced
			}
			return env.cardPower(x) > env.cardPower(y)
		})
		vis = vis[:13]
		sort.Ints(vis)
	}
	const per = 3
	var top [NumHands][per]option
	var spare [NumHands]option
	var cheap [NumHands]float64
	cost, protect := s.preservation()
	protect = protect && b.P.Milk > 0
	need := s.Need - s.Chips
	var held [40]Card
	var idx [5]int
	required := 0
	for i := range s.Hand {
		if s.Hand[i].Forced {
			required++
		}
	}
	var rec func(start, k int)
	rec = func(start, k int) {
		if k > 0 {
			marked := 0
			var pl [5]Card
			var in uint64
			for z := 0; z < k; z++ {
				pl[z] = s.Hand[idx[z]]
				in |= 1 << idx[z]
				if pl[z].Forced {
					marked++
				}
			}
			if marked == required {
				h := held[:0]
				for i := 0; i < n; i++ {
					if in&(1<<i) == 0 {
						c := s.Hand[i]
						if c.Down {
							c = unknown(c)
						}
						h = append(h, c)
					}
				}
				sc := env.previewPlay(pl[:k], h, nil, nil)
				ht, _, _ := classify(pl[:k], env.fl)
				if protect && sc >= need {
					v := 0.
					for _, x := range idx[:k] {
						v += cost[x]
					}
					if spare[ht].cards == nil || v < cheap[ht] || v == cheap[ht] && sc > spare[ht].score {
						cheap[ht] = v
						spare[ht] = option{act: APlay, cards: append([]int(nil), idx[:k]...), score: sc, kind: ht}
					}
				}
				t := &top[ht]
				for q := 0; q < per; q++ {
					if t[q].cards == nil || sc > t[q].score || (sc == t[q].score && k > len(t[q].cards) && q > 0) {
						copy(t[q+1:], t[q:per-1])
						t[q] = option{act: APlay, cards: append([]int(nil), idx[:k]...), score: sc, kind: ht}
						break
					}
				}
			}
		}
		if k == 5 {
			return
		}
		for i := start; i < len(vis); i++ {
			idx[k] = vis[i]
			rec(i+1, k+1)
		}
	}
	rec(0, 0)
	var out []option
	for t := range top {
		for _, o := range top[t] {
			if o.cards != nil {
				out = append(out, o)
			}
		}
		if spare[t].cards != nil && top[t][per-1].cards != nil && spare[t].score <= top[t][per-1].score {
			out = append(out, spare[t])
		}
	}
	sort.Slice(out, func(a, c int) bool { return out[a].score > out[c].score })
	return out
}

// unknown stands for a face-down card in scoring: no bonus is ever counted from it.
func unknown(c Card) Card {
	return Card{ID: c.ID, Rank: 8, Suit: Hearts, Debuff: true, Down: true, Forced: c.Forced}
}

// take splits the hand into played and held cards. Face-down cards that stay are kept unknown.
func (s *State) take(cards []int) (pl, held []Card) {
	var in uint64
	for _, i := range cards {
		pl = append(pl, s.Hand[i])
		in |= 1 << i
	}
	for i := range s.Hand {
		if in&(1<<i) == 0 {
			c := s.Hand[i]
			if c.Down {
				c = unknown(c)
			}
			held = append(held, c)
		}
	}
	return
}

func randomEnv(env *Env, pl []Card) bool {
	for i := range env.js {
		if ek := env.eff[i]; ek >= 0 {
			switch env.js[ek].Kind {
			case JMisprint, JBloodstone, JSpace:
				return true
			}
		}
	}
	for i := range pl {
		if pl[i].Enh == ELucky {
			return true
		}
	}
	return env.boss == BHook
}

// sureWin is the chance that a play really reaches the target once dice are rolled.
func (b *SearchBot) sureWin(s *State, env *Env, o *option, need float64) float64 {
	pl, held := s.take(o.cards)
	if !randomEnv(env, pl) {
		return 1
	}
	n, k := 60, 0
	for i := 0; i < n; i++ {
		h := held
		if env.boss == BHook {
			h = removeForHook(append([]Card(nil), held...), b.rng)
		}
		if env.previewPlay(pl, h, b.rng, nil) >= need {
			k++
		}
	}
	return float64(k) / float64(n)
}

// winValue ranks plays that all win: keep paying cards in hand, earn money, waste little.
func (b *SearchBot) winValue(s *State, env *Env, o *option) float64 {
	pl, held := s.take(o.cards)
	var out Out
	env.previewPlay(pl, held, nil, &out)
	v := 10 + out.Money
	for i := range held {
		c := &held[i]
		if c.Debuff {
			continue
		}
		if c.Enh == EGold {
			v += 3
		}
		if c.Seal == SBlue && s.usedC() < s.CSlots {
			v += 4
		}
	}
	for i := range pl {
		if pl[i].Enh == EGlass && !pl[i].Debuff && out.Mask&(1<<i) != 0 {
			v -= 1.5
		}
	}
	for i := range out.Js {
		if i < len(s.Jokers) && out.Js[i].Kind == s.Jokers[i].Kind {
			d := out.Js[i].N - s.Jokers[i].N
			switch out.Js[i].Kind {
			case JRunner, JSquare, JWee:
				v += d / 10
			case JRideTheBus, JTrousers:
				v += d
			case JVampire, JObelisk:
				v += 8 * d
			}
		}
	}
	v += float64(out.Tarots) * 3
	return v - 0.05*float64(len(o.cards)) + 1e-9*math.Min(o.score, 1e8)
}

// milk uses spare discards for value before the winning hand, when the win is certain either way.
func (b *SearchBot) milk(s *State, env *Env, win *option, need float64) (Action, bool) {
	if s.DiscLeft <= 0 || s.boss() == BSerpent || s.boss() == BCerulean {
		return Action{}, false
	}
	want := false
	green := false
	for i := range s.Jokers {
		switch s.Jokers[i].Kind {
		case JGreenJoker, JRamen, JBanner, JDelayedGrat:
			green = true
		}
	}
	if green {
		return Action{}, false
	}
	var in uint64
	for _, x := range win.cards {
		in |= 1 << x
	}
	var idx []int
	faces := 0
	for i := range s.Hand {
		if in&(1<<i) != 0 || s.Hand[i].Down || len(idx) >= 5 {
			continue
		}
		c := &s.Hand[i]
		good := c.Seal == SPurple && s.usedC() < s.CSlots
		for j := range s.Jokers {
			if s.Jokers[j].Debuff {
				continue
			}
			switch s.Jokers[j].Kind {
			case JMail:
				good = good || (c.Rank == s.Jokers[j].T && c.Enh != EStone)
			case JCastle:
				good = good || isSuit(c, s.Jokers[j].T, env.fl.smeared)
			case JYorick:
				good = true
			case JFaceless:
				if env.isFace(c) {
					faces++
				}
			}
		}
		if (good || (s.hasJ(JFaceless) && env.isFace(c))) && c.Enh != EGold && c.Seal != SBlue && !env.holdWorth(c) {
			idx = append(idx, i)
			want = want || good
		}
	}
	if s.hasJ(JFaceless) && faces >= 3 {
		want = true
	}
	if !want || len(idx) == 0 {
		return Action{}, false
	}
	// held cards may matter to the win: check it still wins without them
	pl, _ := s.take(win.cards)
	e2 := *env
	e2.disc--
	if e2.previewPlay(pl, nil, nil, nil) < need*1.02 || randomEnv(env, pl) {
		return Action{}, false
	}
	return Action{Kind: ADiscard, Cards: idx, Why: "spare discard for value"}, true
}

// playAction orders the chosen cards for the highest score.
func (b *SearchBot) playAction(s *State, env *Env, cards []int, why string) Action {
	pl, held := s.take(cards)
	best := env.previewPlay(pl, held, nil, nil)
	idx := append([]int(nil), cards...)
	special := env.hasPer
	for i := range pl {
		special = special || pl[i].Enh != ENone || pl[i].Ed != EdNone || pl[i].Seal == SRed
	}
	for i := range env.js {
		special = special || env.js[i].Kind == JHangingChad
	}
	if special && len(idx) > 1 {
		perm := append([]int(nil), cards...)
		var pbuf [5]Card
		var rec func(k int)
		rec = func(k int) {
			if k == len(perm) {
				for i, x := range perm {
					pbuf[i] = s.Hand[x]
				}
				if sc := env.previewPlay(pbuf[:len(perm)], held, nil, nil); sc > best+0.5 {
					best = sc
					copy(idx, perm)
				}
				return
			}
			for i := k; i < len(perm); i++ {
				perm[k], perm[i] = perm[i], perm[k]
				rec(k + 1)
				perm[k], perm[i] = perm[i], perm[k]
			}
		}
		rec(0)
	}
	return Action{Kind: APlay, Cards: idx, Why: why}
}

// options lists the plays and discards worth simulating.
func (b *SearchBot) options(s *State, env *Env, plays []option, forced int) []option {
	var opts []option
	seen := map[uint64]bool{}
	add := func(o option) {
		if forced >= 0 {
			if o.act == ADiscard {
				o.cards = requireMarked(s.Hand, o.cards)
			}
			if !coversMarked(s.Hand, o.cards) {
				return
			}
		}
		var m uint64
		for _, i := range o.cards {
			m |= 1 << i
		}
		if o.act == ADiscard {
			m |= 1 << 63
		}
		if len(o.cards) == 0 || seen[m] {
			return
		}
		seen[m] = true
		opts = append(opts, o)
	}
	dc := countCards(s.Draw)
	for i := range s.Hand {
		if s.Hand[i].Down {
			dc.add(&s.Hand[i], 1)
		}
	}
	rf := env.makeRefs()
	pl := env.plans(s.Hand, &dc, max(1, s.DiscLeft), &rf, nil)
	// plays: best per type, bare and padded with cards the plan does not need
	kinds := 0
	seenK := map[HandType]bool{}
	for i := range plays {
		o := plays[i]
		if seenK[o.kind] || (o.score < plays[0].score*0.05 && i > 0) {
			continue
		}
		seenK[o.kind] = true
		kinds++
		if kinds > 5 {
			break
		}
		o.why = "play " + handNames[o.kind]
		add(o)
		if len(o.cards) < 5 {
			c := cand{n: uint8(len(o.cards))}
			for z, x := range o.cards {
				c.idx[z] = uint8(x)
			}
			for v := 0; v < 2 && v < len(pl)+1; v++ {
				var keep uint32
				if v < len(pl) {
					keep = pl[v].keep
				}
				p := env.pad(s.Hand, c, keep)
				q := o
				q.cards = nil
				for _, x := range p {
					q.cards = append(q.cards, int(x))
				}
				if faceDown(s, q.cards) {
					q.score = 0
					add(q)
					continue
				}
				p2, h2 := s.take(q.cards)
				q.score = env.previewPlay(p2, h2, nil, nil)
				if q.score >= o.score*0.7 {
					add(q)
				}
			}
		}
	}
	if s.DiscLeft > 0 {
		for i := range pl {
			if i >= 7 {
				break
			}
			idx := env.throwAway(s.Hand, pl[i].keep)
			if forced >= 0 {
				idx = requireMarked(s.Hand, idx)
			}
			add(option{act: ADiscard, cards: idx, kind: pl[i].kind, why: "discard towards " + handNames[pl[i].kind]})
			if i < 2 && len(idx) > 3 {
				add(option{act: ADiscard, cards: append([]int(nil), idx[:len(idx)-2]...), kind: pl[i].kind, why: "small discard"})
			}
		}
	}
	if b.P.Farm > 0 {
		extraDiscards(s, env, plays, forced, add)
		if b.P.Tactical > 0 {
			moreOptions(s, env, plays, forced, add)
			if forced < 0 {
				openingPlays(s, env, add)
			}
		}
	}
	blockedDraw(s, env, pl, forced, add)
	if b.P.Fog > 0 {
		hiddenOptions(s, env, plays, forced, add)
	}
	return opts
}

func (b *SearchBot) rollouts(s *State, env *Env, opts []option, need float64) option {
	unseen := append([]Card(nil), s.Draw...)
	down := 0
	for i := range s.Hand {
		if s.Hand[i].Down {
			c := s.Hand[i]
			c.Down = false
			unseen = append(unseen, c)
			down++
		}
	}
	for i := range unseen {
		unseen[i].Down = false
	}
	dcAll := countCards(unseen)
	rf := env.makeRefs()
	size := s.curHandSize()
	base := b.rng.U64()
	cb := make([]cand, 0, 40)
	pb := make([]plan, 0, 24)
	q := &roller{cbuf: cb, pbuf: pb}
	dbuf := make([]Card, 0, len(unseen))
	handVal := 0.012 // worth of one unused hand ($1) against losing the run
	if s.Money > 25*3 {
		handVal = 0.006
	}
	main := engineHand(s)
	bones := s.hasJ(JMrBones)
	eval := func(o *option, from, to int) {
		bonus := 0.
		random := false
		covered := faceDown(s, o.cards)
		if o.act == APlay && !covered {
			pl, _ := s.take(o.cards)
			random = randomEnv(env, pl)
			if b.P.Farm > 0 {
				bonus = s.playValue(env, o, main, false)
			}
		} else if b.P.Farm > 0 && o.act == ADiscard {
			bonus = s.discardValue(env, o.cards, main)
		}
		if b.P.Fog > 0 {
			if o.act == ADiscard && down > 0 {
				for _, i := range o.cards {
					if s.Hand[i].Down {
						bonus += .36
					}
				}
			}
			if o.act == ADiscard && env.boss == BFish && down == 0 {
				bonus -= 1.55
			}
		}
		bonus = bound(bonus, -7, 9) * b.P.Farm * handVal
		start := *env
		dna := 0
		if o.act == APlay {
			dna = env.dnaCopies(len(o.cards))
		}
		if b.P.Tactical > 0 && !covered {
			start = afterAction(s, env, o) // already includes Hologram's gain
		} else {
			start.dnaGrowth(dna)
		}
		for k := from; k < to; k++ {
			q.e = start
			q.rng = NewRNG(base + uint64(k)*7919)
			q.draw = append(dbuf[:0], unseen...)
			q.dc = dcAll
			q.hand = q.handBuf[:0]
			for i := range s.Hand {
				if s.Hand[i].Down {
					c := q.reveal(env.boss == BMark && b.P.Fog > 0)
					q.hand = append(q.hand, c)
				} else {
					q.hand = append(q.hand, s.Hand[i])
				}
			}
			q.newBacks = 0
			q.need, q.hands, q.disc, q.size, q.r = need, s.HandsLeft, s.DiscLeft, size, rf
			var v float64
			if o.act == APlay {
				sc := o.score
				idx := make([]uint8, len(o.cards))
				for z, x := range o.cards {
					idx[z] = uint8(x)
				}
				if random || down > 0 {
					var pl [5]Card
					var h [40]Card
					var in uint64
					for z, x := range o.cards {
						pl[z] = q.hand[x]
						in |= 1 << x
					}
					w := 0
					for i := range q.hand {
						if in&(1<<i) == 0 {
							h[w] = q.hand[i]
							w++
						}
					}
					if env.boss == BHook {
						hook := *q.rng
						held := removeForHook(h[:w], &hook)
						dice := NewRNG(base + uint64(k)*3571 + 5323)
						sc = env.previewPlay(pl[:len(o.cards)], held, dice, nil)
					} else {
						sc = env.previewPlay(pl[:len(o.cards)], h[:w], q.rng, nil)
					}
				}
				q.applyPlay(idx, sc, dna)
			} else {
				q.applyDiscard(o.cards)
			}
			left := q.finish()
			if left >= 0 {
				o.clears++
				v = 1 + handVal*float64(left) + bonus
			} else {
				done := (s.Need - q.need) / s.Need
				v = 0.1 * math.Max(0, math.Min(1, done))
				if bones && done >= .25 {
					v += .60
				}
			}
			o.sum += v
			o.n++
		}
	}
	rank := func(list []option) {
		sort.SliceStable(list, func(a, c int) bool {
			return list[a].sum/float64(list[a].n) > list[c].sum/float64(list[c].n)
		})
	}
	for i := range opts {
		eval(&opts[i], 0, b.P.Roll1)
	}
	rank(opts)
	if len(opts) > 5 {
		opts = opts[:5]
	}
	for i := range opts {
		eval(&opts[i], b.P.Roll1, b.P.Roll1+b.P.Roll2)
	}
	rank(opts)
	if len(opts) > 2 {
		opts = opts[:2]
	}
	if len(opts) > 1 && opts[0].sum-opts[1].sum < 0.08*float64(opts[0].n) {
		for i := range opts {
			eval(&opts[i], b.P.Roll1+b.P.Roll2, b.P.Roll1+b.P.Roll2+b.P.Roll3)
		}
		rank(opts)
	}
	o := opts[0]
	o.why = fmt.Sprintf("%s (sampled clears %d/%d)", o.why, o.clears, o.n)
	return o
}

func contains(l []int, x int) bool {
	for _, v := range l {
		if v == x {
			return true
		}
	}
	return false
}
