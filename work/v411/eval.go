package main

import "math"

// Handwritten rule switches, dollar values, score margins, and sample counts.
// All choices use the current game state and explicit rules. No learned model.
type Params struct {
	PlasmaPlan float64
	Bridge     float64
	Forward    float64
	Style      float64
	Fog        float64
	BlindPlan  float64
	Copy       float64

	Tactical float64
	Foil     float64
	Gold     float64
	Milk     float64

	Trade  float64
	Charge float64

	Post      float64
	Open      float64
	Normalize float64
	Xmult     float64
	Guard     float64
	RentLimit float64
	Tempo     float64

	Bank   float64
	Early  float64
	Growth float64
	Stick  float64
	Levels float64
	Reveal float64

	Farm float64

	Cushion   float64
	Team      float64
	Keep      float64
	TagRate   float64
	Prebuy    float64
	Horizon   float64
	Kappa     float64 // log-score growth expected per dollar spent later
	SpendCap  float64 // dollars a single shop can turn into growth
	Drift     float64 // log-score growth per shop that costs nothing (packs, free finds)
	Sigma     float64 // width of the pass/fail curve in log-score
	Interest  float64 // rounds of interest credited to money kept
	Deals     int     // sample deals per strategy when judging a build
	Roll1     int     // rollouts per option, first pass
	Roll2     int     // second pass
	Roll3     int     // final pass
	Pool      int     // random Jokers sampled when pricing packs and rerolls
	MinGain   float64 // smallest gain worth spending on
	Reroll    float64 // scale on the value of rerolling
	Tarot     float64 // log-score value of a typical tarot
	PackScale float64
	Utility   float64 // scale on Joker side benefits
	Next      float64 // weight on the very next blind
	Voucher   float64
	Decay     float64 // weight of each later ante
	Scale     float64 // trust in projected Joker growth
	Every     float64 // weight of the small and big blinds beside the boss
	Ambition  float64 // value of log-score beyond what the blinds ask for
	Income    float64 // trust in money that Jokers bring in
	Luck      float64 // spread of build growth per round, in log-score
	Measured  float64 // 1 = use measured growth of scaling Jokers
	Far       float64 // 1 = judge later antes with the build as it should look by then
	BgMult    float64 // Mult and Chips that levels add per round
	BgChips   float64
	Fill      float64 // log-score a typical late Joker adds
	FillTime  float64 // rounds needed to find one
	Skip      float64 // trust in the rewards for skipping a blind (0 = never skip)
	Smart     float64 // 1 = measure what a Tarot card does to this deck before choosing it
	Floor     float64 // no blind counts as more hopeless than this chance
	Bare      float64 // 1 = expect growth from an empty line-up too
	PkArc     float64 // trust in each kind of pack
	PkCel     float64
	PkStd     float64
	PkBuf     float64
	PkSpe     float64
	Panic     float64 // spend freely when the chance to clear the next blind is below this
	Rent      float64 // weight of a Rental Joker's $3 a round
	PanicGain float64 // smallest rise in that chance worth buying
	Lease     float64 // rounds that a Rental Joker is expected to stay before it is sold
	BossSim   float64 // 1 = plan for the visible boss, 0 = ignore it
}

func DefaultParams() Params {
	return Params{
		PlasmaPlan: 1, Bridge: 1, Forward: .45, Style: 1, Fog: 1, BlindPlan: 1, Copy: 1,
		Tactical: 1, Foil: 1, Gold: 1, Milk: 1, Trade: 1, Charge: 1,
		Post: 1, Open: 1, Normalize: 1, Xmult: 1, Guard: 1,
		RentLimit: 1, Tempo: 1, Bank: 1, Early: 1, Growth: 1.14, Stick: 1,
		Levels: 1, Reveal: 1, Farm: 1.45, Cushion: 1, Team: 1,
		Keep: 1, TagRate: 1.32, Prebuy: 1, Horizon: 1, Kappa: 0.028, SpendCap: 15,
		Drift: -0.035, Sigma: 0.45, Luck: 0.3, Interest: 6, Income: 0.45, Rent: 1,
		Lease: 4, Deals: 30, Roll1: 8, Roll2: 24, Roll3: 60, Pool: 14,
		MinGain: 0.004, Next: 0.5, Every: 0.2, Decay: 1, Ambition: 0.14, Floor: 0.005,
		BossSim: 1, Far: 1, Bare: 1, Measured: 1, Scale: 0.8, BgMult: 0.4,
		BgChips: 3, Fill: 0.31, FillTime: 6, Reroll: 0.62, PackScale: 1.08, PkArc: 1,
		PkCel: 1.04, PkStd: 0.8, PkBuf: 1.12, PkSpe: 1, Tarot: 0.05, Smart: 1.3,
		Voucher: 0.8, Utility: 1, Skip: 0.7, Panic: 0.7, PanicGain: 0.04,
	}
}

type sampleHand struct {
	cands []readyPlay
	left  int8
	disc  int8
	deckN int8
}

// readyPlay is a candidate split and classified in advance.
type readyPlay struct {
	n        uint8
	c        cls
	pl, held []Card
}

// Split each candidate once. Its selected and held cards occupy one
// contiguous immutable row. Reuse the classification and card weights to
// decide how this drawing strategy refills its next hand.
func (e *Env) ready(hand []Card, refs *refs) ([]readyPlay, cand) {
	var buf [32]cand
	cs := e.gen(hand, buf[:0])
	out := make([]readyPlay, len(cs))
	rows := make([]Card, len(cs)*len(hand))
	var p [5]Card
	var h [16]Card
	var best cand
	bv := -1.
	for i := range cs {
		pl, he := cs[i].split(hand, &p, &h)
		r := &out[i]
		r.n = cs[i].n
		r.pl = rows[:len(pl):len(pl)]
		r.held = rows[len(pl):len(hand):len(hand)]
		copy(r.pl, pl)
		copy(r.held, he)
		rows = rows[len(hand):]
		r.c.ht, r.c.contains, r.c.mask = classify(pl, e.fl)
		v := refs[r.c.ht]
		for k := range pl {
			v += .01 * e.cardPower(&pl[k])
		}
		if v > bv {
			best, bv = cs[i], v
		}
	}
	return out, best
}

const numStrat = 5 // rank groups, flushes, straights, high ranks, low ranks

// deals are sample rounds dealt from the current deck under several fixed drawing strategies.
// They do not depend on the Jokers, so many builds can be compared on the same cards.
type deals struct {
	r    [numStrat][][]sampleHand // [strategy][sample][hand], dealt when first asked for
	n    int
	deal func(st, k int) []sampleHand
}

func (d *deals) round(st, k int) []sampleHand {
	for len(d.r[st]) <= k {
		d.r[st] = append(d.r[st], d.deal(st, len(d.r[st])))
	}
	return d.r[st][k]
}

func stratRefs(st int) (r refs) {
	for t := range r {
		b := handBases[t]
		r[t] = (b.chips + 30) * b.mult
	}
	switch st {
	case 0:
		r[Straight], r[Flush], r[StraightFlush] = 0, 0, 0
	case 1:
		r[Flush] *= 12
	case 2:
		r[Straight] *= 12
		r[Flush] = 0
	case 3, 4:
		r[Straight], r[Flush] = 0, 0
	}
	return
}

func buildDeals(s *State, H, D, size, n int, seed uint64) *deals {
	d := &deals{n: n}
	deck := s.fullDeck()
	sortInventory(deck)
	for i := range deck {
		deck[i].Down, deck[i].Forced = false, false
	}
	env := s.NewEnv(0, 0)
	fl, prob, face := env.fl, env.prob, env.face
	*env = Env{fl: fl, prob: prob, face: face, boss: env.boss}
	for i := range env.hands {
		env.hands[i].Level = 1
	}
	env.setJokers(nil)
	env.fl, env.prob, env.face = fl, prob, face
	if size > 14 {
		size = 14
	}
	draw := make([]Card, len(deck))
	dc := countCards(deck)
	d.deal = func(st, k int) (out []sampleHand) {
		// This cache is local to one bot and deals are generated serially.
		copy(draw, deck)
		var pbuf [24]plan
		out = make([]sampleHand, 0, H)
		rf := stratRefs(st)
		q := &roller{e: *env, draw: draw, size: size, rng: NewRNG(seed*1000 + uint64(k)), r: rf}
		q.dc = dc
		q.hand = q.handBuf[:0]
		q.refill()
		disc := D
		for h := H; h > 0 && len(q.hand) > 0; h-- {
			tries := 0
			for disc > 0 && tries < 6 {
				tries++
				var keep uint32
				if st >= 3 { // keep faces/aces, or small cards, plus pairs
					for i := range q.hand {
						c := &q.hand[i]
						hi := c.Rank >= 11 || c.Enh == EStone
						if hi == (st == 3) || c.Enh > ENone || c.Seal > 0 || c.Ed > 0 {
							keep |= 1 << i
						}
					}
				} else {
					pl := q.e.plans(q.hand, &q.dc, disc, &rf, pbuf[:0])
					if len(pl) == 0 {
						break
					}
					_, sc := stratBest(&q.e, q.hand, &rf)
					if pl[0].val <= sc*1.05 {
						break
					}
					keep = pl[0].keep
				}
				t := q.e.throwAway(q.hand, keep)
				if len(t) == 0 {
					break
				}
				var m uint32
				for _, x := range t {
					m |= 1 << x
				}
				disc--
				q.remove(m)
				q.refill()
			}
			sh := sampleHand{left: int8(h - 1), disc: int8(disc), deckN: int8(len(q.draw))}
			var b cand
			sh.cands, b = env.ready(q.hand, &rf)
			out = append(out, sh)
			idx := q.e.pad(q.hand, b, 0)
			var m uint32
			for _, x := range idx {
				m |= 1 << x
			}
			q.remove(m)
			q.refill()
		}
		return out
	}
	return d
}

// stratBest picks the play a drawing strategy would make, by hand type first.
func stratBest(e *Env, hand []Card, r *refs) (cand, float64) {
	var buf [32]cand
	cs := e.gen(hand, buf[:0])
	var best cand
	bv := -1.0
	for _, c := range cs {
		var p [5]Card
		for i := uint8(0); i < c.n; i++ {
			p[i] = hand[c.idx[i]]
		}
		ht, _, _ := classify(p[:c.n], e.fl)
		v := r[ht]
		for i := uint8(0); i < c.n; i++ {
			v += 0.01 * e.cardPower(&p[i])
		}
		if v > bv {
			bv, best = v, c
		}
	}
	return best, bv
}

// build summarises how a set of Jokers and levels performs on sample rounds.
type build struct {
	lnT   []float64 // log of each sample round's total, for the best strategy
	mean  float64
	strat int
	freq  [NumHands]float64 // plays per round by hand type
	money float64           // dollars earned per round by playing
}

func (e *Env) runDeals(d *deals, only int) build { return e.runSome(d, only, 1<<30) }

// Accumulate raw sums. Finalists continue from the same preview samples
// instead of scoring that first third a second time.
func (e *Env) accumulate(d *deals, st, lim int, b *build) {
	base, oMouth := e.hands, e.mouth
	if b.lnT == nil {
		b.strat = st
		b.lnT = make([]float64, 0, lim)
	}
	for k := len(b.lnT); k < lim; k++ {
		round := d.round(st, k)
		tot := 0.0
		for i := range round {
			sh := &round[i]
			e.left, e.disc, e.deckN = int(sh.left), int(sh.disc), int(sh.deckN)
			bs := -1.0
			bi := -1
			for c := range sh.cands {
				rp := &sh.cands[c]
				if s := e.scoreAs(rp.pl, rp.held, nil, nil, rp.c); s > bs {
					bs, bi = s, c
				}
			}
			if bi < 0 {
				continue
			}
			tot += bs
			ht := sh.cands[bi].c.ht
			e.hands[ht].Played++
			e.hands[ht].PlayedRound++
			if e.boss == BMouth && e.mouth < 0 {
				e.mouth = int8(ht)
			}
			b.freq[ht]++
			if len(e.js) > 0 {
				b.money += e.cardMoney(sh.cands[bi].pl)
			}
		}
		e.hands = base
		e.mouth = oMouth
		l := math.Log(tot + 1)
		b.lnT = append(b.lnT, l)
		b.mean += l
	}

}
func (e *Env) runSome(d *deals, only, lim int) (best build) {
	n := min(lim, d.n)
	window := n
	var trial [numStrat]build
	first, last := 0, numStrat
	if only >= 0 {
		first, last = only, only+1
	}
	if only < 0 && n == d.n && n >= 15 {
		window = n / 3
	}
	for st := first; st < last; st++ {
		e.accumulate(d, st, window, &trial[st])
	}
	best.mean = -1e9
	finish := func(st int) {
		x := &trial[st]
		if window < n {
			e.accumulate(d, st, n, x)
		}
		mean := x.mean / float64(n)
		if mean > best.mean {
			best = *x
			best.mean = mean
			best.money /= float64(n)
			for i := range best.freq {
				best.freq[i] /= float64(n)
			}
		}
	}
	if window == n {
		for st := first; st < last; st++ {
			finish(st)
		}
		return
	}
	var means [numStrat]float64
	for i := range trial {
		means[i] = trial[i].mean / float64(window)
	}
	x, y := 0, -1
	for st := 1; st < numStrat; st++ {
		if means[st] > means[x] {
			x, y = st, x
		} else if y < 0 || means[st] > means[y] {
			y = st
		}
	}
	finish(x)
	if means[y] > means[x]-.6 {
		finish(y)
	}
	return
}

func (e *Env) cardMoney(pl []Card) (m float64) {
	for i := range pl {
		c := &pl[i]
		if c.Debuff {
			continue
		}
		if c.Seal == SGold {
			m += 3
		}
		if c.Enh == ELucky {
			m += 20.0 / 15
		}
		for k := range e.js {
			if ek := e.eff[k]; ek >= 0 {
				switch e.js[ek].Kind {
				case JBusiness:
					if e.isFace(c) {
						m += 1
					}
				case JRoughGem:
					if isSuit(c, Diamonds, e.fl.smeared) {
						m++
					}
				case JTicket:
					if c.Enh == EGold {
						m += 4
					}
				}
			}
		}
	}
	return
}

// growthPerRound says how a Joker's counter is expected to move each round.
func projectJoker(j *Joker, rounds float64, b *build, s *State, trust float64) {
	r := rounds * trust
	plays := 0.0
	for _, f := range b.freq {
		plays += f
	}
	use := math.Min(1, 2.6/math.Max(plays, 1)) // rounds usually end before every hand is played
	str := (b.freq[Straight] + b.freq[StraightFlush]) * use
	two := (b.freq[TwoPair] + b.freq[FullHouse] + b.freq[FlushHouse]) * use
	if s.measured > 0 { // average growth per round seen over 1,200 simulated runs
		early := s.Ante <= 3
		per := 0.0
		switch j.Kind {
		case JGreenJoker:
			per = 0.8
		case JRideTheBus:
			per = 0.8
			if b.strat == 3 {
				per = 0
			}
		case JSquare:
			per = 4.4
		case JVampire:
			per = 0.05
		case JHologram:
			per = 0.17
		case JConstellation:
			per = 0.12
			if early {
				per = 0.1
			}
		case JLuckyCat, JGlass:
			per = 0.07
		case JCastle:
			per = 8.3
		case JWee:
			per = 6
		case JFlash:
			per = 1.1
		case JRedCard:
			per = 0.15
		case JTrousers:
			per = 1.8 * math.Min(1.3, two/0.9)
		}
		if per != 0 {
			j.N += per * rounds
			return
		}
	}
	switch j.Kind {
	case JGreenJoker:
		j.N += 0.6 * r
	case JRideTheBus:
		if b.strat != 3 {
			j.N += 1.0 * r
		}
	case JRunner:
		j.N += 15 * str * r
	case JTrousers:
		j.N += 2 * two * r
	case JSquare:
		j.N += 4 * 0.8 * r
	case JVampire:
		j.N += 0.07 * r
	case JHologram:
		j.N += 0.08 * r
	case JConstellation:
		j.N += 0.08 * r
	case JLuckyCat, JGlass:
		j.N += 0.05 * r
	case JCampfire:
		j.N += 0.2
	case JCastle:
		j.N += 5 * r
	case JWee:
		j.N += 5 * r
	case JFlash:
		j.N += 2 * r
	case JRedCard:
		j.N += 0.7 * r
	case JCeremonial:
		j.N += 0.5 * r
	case JMadness:
		j.N += 0.1 * r
	case JCaino:
		j.N += 0.08 * r
	case JYorick:
		j.N += 0.45 * r
	case JHitTheRoad:
		j.N = 1.25
	case JObelisk:
		j.N = 1.1
	case JIceCream:
		j.N -= 5 * 2.5 * rounds
		if j.N <= 0 {
			j.N = 0
		}
	case JPopcorn:
		j.N = math.Max(0, j.N-4*rounds)
	case JRamen:
		j.N = math.Max(1, j.N-0.1*rounds)
	case JSelzer:
		j.N -= 2.5 * rounds
	case JTurtleBean:
		j.N = math.Max(0, j.N-rounds)
	}
}

// upkeep is a Joker's side benefit per round: dollars, and log-score growth from things it makes.
func upkeep(j *Joker, s *State, b *build) (money, grow float64) {
	if j.Debuff {
		return
	}
	switch j.Kind {
	case JGolden:
		money = 4
	case JCloud9:
		for _, c := range s.fullDeck() {
			if c.Rank == 9 && c.Enh != EStone {
				money++
			}
		}
	case JRocket:
		money = j.N + 2
	case JToTheMoon:
		money = 2.5
	case JSatellite:
		money = 2.5
	case JDelayedGrat:
		money = 1.5
	case JEgg:
		money = 1.6
	case JGift:
		money = 0.5 * float64(len(s.Jokers)+1)
	case JMail:
		money = 3
	case JFaceless:
		money = 2.2
	case JReservedParking:
		money = 2
	case JTodoList:
		money = 1.8
	case JTrading:
		money, grow = 2.5, 0.008
	case JMatador:
		money = 1.5
	case JCreditCard:
		money = 0.3
	case JChaos:
		money = 1.5
	case JRiffRaff:
		if s.usedJ() < s.Slots-1 {
			money = 3
		}
	case JCartomancer:
		grow = 0.035
	case JHallucination:
		grow = 0.015
	case JSuperposition:
		grow = 0.02 * b.freq[Straight]
	case JVagabond:
		grow = 0.01
		if s.Money < 8 {
			grow = 0.03
		}
	case J8Ball:
		grow = 0.008
	case JSeance:
		grow = 0.004
	case JSixthSense:
		grow = 0.008
	case JPerkeo:
		grow = 0.09
	case JCertificate:
		grow = 0.02
	case JDna:
		grow = 0.03
	case JHiker:
		grow = 0.012
	case JSpace:
		grow = 0.05
	case JBurnt:
		grow = 0.06
	case JMarble:
		grow = -0.005
	case JInvisible:
		grow = 0.05
	case JAstronomer:
		money, grow = 1, 0.03
	case JMrBones:
		grow = 0.01
	case JChicot:
		grow = 0.04
	case JLuchador:
		grow = 0.012
	case JDietCola:
		money = 0.8
	case JRingMaster:
		grow = 0.003
	case JOops:
		grow = 0.004
	case JErosion, JFortuneTeller, JThrowback:
		grow = 0.004
	case JBlueprint, JBrainstorm:
		grow = 0.012
	}
	return
}

// Eval judges states inside one shop visit, reusing the same sample deals.
type Eval struct {
	p     *Params
	seed  uint64
	cache map[dealKey]*deals
	cores map[[2]uint64]*core
}

type dealKey struct {
	h, d, size, n int
	fl            handFlags
	face          bool
	deckHash      uint64
	boss          Boss
}

func deckHash(s *State) uint64 {
	var h uint64 = 1469598103934665603
	t := uint64(0)
	for _, p := range [3][]Card{s.Hand, s.Draw, s.Gone} {
		for i := range p {
			c := &p[i]
			v := uint64(c.Rank) | uint64(c.Suit)<<4 | uint64(c.Enh)<<6 | uint64(c.Ed)<<10 | uint64(c.Seal)<<13 | uint64(uint16(c.Bonus))<<16
			if c.Debuff {
				v |= 1 << 40
			}
			v = (v + 0x9E3779B97F4A7C15) * 0xBF58476D1CE4E5B9
			v ^= v >> 27
			t += v * 0x94D049BB133111EB
		}
	}
	return h ^ t
}

func (v *Eval) deals(s *State, fl handFlags, face bool, H, D, size, n int, hash uint64) *deals {
	k := dealKey{H, D, size, n, fl, face, hash, s.boss()}
	if d, ok := v.cache[k]; ok {
		return d
	}
	d := buildDeals(s, H, D, size, n, v.seed)
	v.cache[k] = d
	return d
}

func logistic(x float64) float64 { return 1 / (1 + math.Exp(-x)) }

// Value estimates the log of the chance to clear every remaining ante from this state. It looks at
// the score the build makes now, what its Jokers should grow to, and what the money can still buy.
func (v *Eval) Value(s *State, hash uint64) (float64, build) {
	return v.value(s, hash, v.p.Deals, 0)
}

// core is the part of a judgement that depends on the build and not on the money.
type core struct {
	check              forecast
	now                build
	atBoss             []float64
	slope              float64
	bossCut            float64
	income, grow, rent float64
	lease              float64 // rent that ends when the Joker is sold
}

func (v *Eval) coreKey(s *State, hash uint64, n int) [2]uint64 {
	a, b := hash, uint64(0x9E3779B97F4A7C15)
	mix := func(x uint64) {
		a = (a ^ x) * 0xBF58476D1CE4E5B9
		a ^= a >> 29
		b = (b + x) * 0x94D049BB133111EB
		b ^= b >> 31
	}
	flag := func(x bool) uint64 {
		if x {
			return 1
		}
		return 0
	}
	mix(uint64(n) | uint64(s.Ante+8)<<16 | uint64(s.Blind)<<24 | uint64(s.Boss)<<32 | flag(s.BossOff)<<40 | uint64(s.Phase)<<48)
	mix(uint64(s.HandsMax) | uint64(s.DiscMax)<<8 | uint64(s.HandSize)<<16 | uint64(s.Slots)<<24 | uint64(s.Skips)<<32 | uint64(s.Tarots)<<40 | uint64(s.roundHands())<<52)
	mix(uint64(s.PlayedRun) | uint64(s.roundDisc())<<32 | uint64(s.curHandSize())<<40 | uint64(uint8(s.Mouth))<<48)
	cash := s.Money < 8 && s.hasJ(JVagabond)
	for i := range s.Jokers {
		j := &s.Jokers[i]
		mix(uint64(j.Kind) | uint64(j.Ed)<<8 | uint64(j.T)<<16 | uint64(j.T2)<<24 | uint64(uint8(j.Perish))<<32 |
			flag(j.Eternal)<<40 | flag(j.Rental)<<41 | flag(j.Debuff)<<42 | uint64(uint16(j.SellValue()))<<44)
		mix(math.Float64bits(j.N))
		cash = cash || j.Kind == JBull || j.Kind == JBootstraps
	}
	if cash {
		mix(uint64(s.Money + 1000))
	}
	for t := range s.Hands {
		h := &s.Hands[t]
		mix(uint64(h.Level) | uint64(h.Played)<<20 | uint64(h.PlayedRound)<<40)
	}
	if s.Vouchers[VObservatory] {
		mix(78761)
		for _, c := range s.Cons {
			mix(uint64(c.Kind) + 77)
		}
	}
	return [2]uint64{a, b}
}

func (v *Eval) core(s *State, hash uint64, n int) *core {
	key := v.coreKey(s, hash, n)
	if c, ok := v.cores[key]; ok {
		return c
	}
	c := v.makeCore(s, hash, n)
	if v.cores == nil {
		v.cores = map[[2]uint64]*core{}
	}
	v.cores[key] = c
	return c
}

func (v *Eval) makeCore(s *State, hash uint64, n int) *core {
	p := v.p
	last := 8
	if s.Ante > 8 {
		last = s.Ante + 1
	}
	order := bestOrder(s.Jokers)
	js := make([]Joker, len(s.Jokers))
	for i, k := range order {
		js[i] = s.Jokers[k]
	}
	t := *s
	t.Jokers = js
	t.measured = p.Measured
	if p.Normalize > 0 {
		t.BossOff = true
		t.Mouth = -1
		t.DiscUsed = 0
		t.PlayedRound = 0
		t.HandSizeRound = 0
		for i := range t.Hands {
			t.Hands[i].PlayedRound = 0
		}
	}
	env := t.NewEnv(0, 0)
	H, D, size := t.roundHands(), t.roundDisc(), t.curHandSize()
	for i := range js {
		if js[i].Kind == JBurglar && !js[i].Debuff {
			H += 3
			D = 0
		}
	}
	if p.Copy > 0 && t.hasJ(JBurglar) {
		H += 3 * t.copies()
	}
	ds := v.deals(&t, env.fl, env.face, H, D, size, n, hash)
	now := env.runDeals(ds, -1)

	// the same build with its counters grown to the final ante
	roundsLeft := float64(3*(last-s.Ante) + 2 - s.Blind)
	fut := now
	income, grow, rent, lease := 0.0, 0.0, 0.0, 0.0
	for i := range js {
		m, g := upkeep(&js[i], &t, &now)
		if js[i].Rental {
			if js[i].Eternal {
				rent += 3 * p.Rent
			} else {
				lease += 3 * p.Rent
			}
		}
		income += m
		grow += g * p.Utility
	}
	income += now.money * 0.7
	if roundsLeft > 0 && (len(js) > 0 || p.Bare > 0) {
		ju := make([]Joker, len(js))
		copy(ju, js)
		changed := false
		for i := range ju {
			b := ju[i].N
			if ju[i].Perish > 0 && float64(ju[i].Perish) <= roundsLeft {
				ju[i].Debuff = true
				changed = true
			}
			if ju[i].Kind == JGrosMichel {
				ju[i].Debuff = true
				changed = true
			}
			projectJoker(&ju[i], roundsLeft, &now, &t, p.Scale)
			if ju[i].Kind == JSelzer && ju[i].N <= 0 {
				ju[i].Debuff = true
			}
			changed = changed || ju[i].N != b
			if ju[i].Kind == JSupernova {
				changed = true
			}
		}
		if p.Far > 0 {
			fut.mean = v.farMean(env, ds, &now, ju, &t, roundsLeft)
		} else if changed {
			e2 := *env
			e2.eff = nil
			e2.setJokers(ju)
			for h := range e2.hands {
				e2.hands[h].Played += int(now.freq[h] * 0.6 * roundsLeft)
			}
			e2.tarots += int(roundsLeft * 0.5)
			fut = e2.runDeals(ds, now.strat)
		}
	}
	slope := 0.0
	if roundsLeft > 0 {
		slope = (fut.mean - now.mean) / roundsLeft
	}

	atBoss, bossCut := now.lnT, 0.0
	if p.BossSim > 0 && s.Boss != BNone && !t.hasJ(JChicot) {
		bossCut = bossPenalty(s.Boss, len(js))
		if bossMatters(s.Boss) {
			atBoss = v.versusBoss(&t, s.Boss, H, D, size, n, hash).lnT
		}
	}
	check := v.playThrough(&t, H, D, size, n)
	return &core{check, now, atBoss, slope, bossCut, income, grow, rent, lease}
}

func (v *Eval) value(s *State, hash uint64, n int, extra float64) (float64, build) {
	p := v.p
	last := 8
	if s.Ante > 8 {
		last = s.Ante + 1
	}
	c := v.core(s, hash, n)
	now, atBoss, slope := c.now, c.atBoss, c.slope
	bossCut, income, grow, rent := c.bossCut, c.income, c.grow, c.rent
	// money: interest on what is kept, plus income until each boss
	money := float64(s.Money)
	keep := math.Min(money, float64(5*s.interestCap()))
	if keep < 0 {
		keep = 0
	}
	perRound := 6.0 + income*p.Income - rent
	if s.Stake >= 1 {
		perRound-- // no reward for small blinds
	}
	if s.Deck == DGreen {
		keep = 0
	}
	total := 0.0
	w := 1.0
	floor := math.Max(1e-9, p.Floor)
	for a := s.Ante; a <= last; a++ {
		rounds := float64(3*(a-s.Ante) + 2 - s.Blind) // rounds (and shops) before this boss
		g := extra
		sg := math.Sqrt(p.Sigma*p.Sigma + p.Luck*p.Luck*rounds) // growth to come is uncertain
		if rounds > 0 {
			usd := money - c.lease*math.Min(rounds, p.Lease) + perRound*rounds + math.Floor(keep/5)*math.Min(p.Interest, rounds)
			room := p.SpendCap * rounds
			if usd > 0 {
				g += p.Kappa * room * (1 - math.Exp(-usd/room))
			}
			g += p.Drift*rounds + grow*rounds
		}
		up := g + slope*rounds
		var pw float64
		switch {
		case a == s.Ante:
			pw = passProb(atBoss, math.Log(s.needFor(a, 2, s.Boss))-up+bossCut, sg)
		case a%8 == 0: // a finisher we cannot see yet: one in five is the six-times blind
			need := math.Log(s.needFor(a, 2, BNone)) - up
			pw = 0.8*passProb(now.lnT, need+0.25*p.BossSim, sg) + 0.2*passProb(now.lnT, need+math.Log(3), sg)
		default:
			pw = passProb(now.lnT, math.Log(s.needFor(a, 2, BNone))-up+0.1*p.BossSim, sg)
		}
		total += w * math.Log(pw+floor)
		if p.Every > 0 { // the small and big blinds have to be cleared too
			for bl := 0; bl < 2; bl++ {
				if a == s.Ante && bl < s.Blind {
					continue
				}
				n1 := math.Log(s.needFor(a, bl, BNone)) - up*0.97
				total += p.Every * w * math.Log(passProb(now.lnT, n1, sg)+floor)
			}
		}
		if a == s.Ante && s.Blind < 2 && p.Next > 0 {
			n1 := math.Log(s.needFor(a, s.Blind, BNone))
			total += p.Next * math.Log(passProb(now.lnT, n1, p.Sigma)+floor)
		}
		w *= p.Decay
		if a == last { // being stronger is worth something even when every blind looks safe
			total += p.Ambition * (now.mean + up)
		}
	}
	return total, now
}

// farMean is the log-score this build should reach by the final ante. Hands gain levels on the way,
// so a flat bonus counts for less than it does now while a multiplier keeps its worth. Empty slots
// get a typical late Joker, and so does any slot whose Joker would do less than that one.
func (v *Eval) farMean(env *Env, ds *deals, now *build, ju []Joker, s *State, rounds float64) float64 {
	p := v.p
	e := *env
	e.eff = nil
	for h := range e.hands {
		e.hands[h].Played += int(now.freq[h] * 0.6 * rounds)
	}
	e.tarots += int(rounds * 0.5)
	e.bgMult, e.bgChips = p.BgMult*rounds, p.BgChips*rounds
	e.slots = len(ju)
	fill := p.Fill * (1 - math.Exp(-rounds/p.FillTime))
	lim := max(4, p.Deals/3)
	e.setJokers(ju)
	all := e.runSome(ds, now.strat, lim).mean
	var keep []Joker
	buf := make([]Joker, 0, len(ju))
	free := 0
	for i := range ju {
		if !ju[i].Eternal && ju[i].Ed != EdNeg {
			buf = append(append(buf[:0], ju[:i]...), ju[i+1:]...)
			e.setJokers(buf)
			if all-e.runSome(ds, now.strat, lim).mean < fill {
				continue
			}
		}
		if ju[i].Ed != EdNeg {
			free--
		}
		keep = append(keep, ju[i])
	}
	free += s.Slots
	e.setJokers(keep)
	m := e.runDeals(ds, now.strat).mean
	if free > 0 {
		m += fill * float64(free)
	}
	return m
}

// bossMatters says whether a boss changes scores enough to simulate rounds under it.
func bossMatters(b Boss) bool {
	switch b {
	case BClub, BGoad, BWindow, BHead, BPlant, BPillar, BPsychic, BWater, BManacle, BEye, BMouth, BNeedle, BFlint, BArm:
		return true
	}
	return false
}

// bossPenalty is a log-score allowance for bosses whose effect is not simulated.
func bossPenalty(b Boss, jokers int) float64 {
	switch b {
	case BHouse, BWheel, BFish:
		return 0.12
	case BMark, BHook, BOx:
		return 0.15
	case BSerpent, BTooth:
		return 0.08
	case BAmber:
		return 0.15
	case BCerulean:
		return 0.12
	case BVerdant:
		return 0.3
	case BCrimson:
		if jokers > 1 {
			return 0.45
		}
	}
	return 0
}

// versusBoss reruns the sample rounds with the boss's rules in force.
func (v *Eval) versusBoss(t *State, b Boss, H, D, size, n int, hash uint64) build {
	u := *t
	u.Blind, u.BossOff, u.Mouth = 2, false, -1
	switch b {
	case BWater:
		D = 0
	case BNeedle:
		H = 1
	case BManacle:
		size--
	}
	switch b {
	case BClub, BGoad, BWindow, BHead, BPlant, BPillar:
		d := u.fullDeck()
		par, sm := u.hasJ(JPareidolia), u.hasJ(JSmeared)
		for i := range d {
			d[i].Debuff = bossDebuffs(b, &d[i], par, sm)
		}
		u.Draw, u.Hand, u.Gone = d, nil, nil
		hash ^= uint64(b) * 0x9E3779B97F4A7C15
		if par {
			hash++
		}
	}
	env := u.NewEnv(0, 0)
	env.deckN = len(u.Draw)
	ds := v.deals(&u, env.fl, env.face, H, D, size, n, hash)
	return env.runDeals(ds, -1)
}

func passProb(ln []float64, need, sigma float64) float64 {
	t := 0.0
	for _, x := range ln {
		t += logistic((x - need) / (sigma * 0.55))
	}
	return t / float64(len(ln))
}

// jokerRank sorts Jokers: Chips and +Mult first, multipliers last.
func jokerRank(j *Joker) int {
	switch j.Kind {
	case JStencil, JLoyaltyCard, JSteelJoker, JBlackboard, JConstellation, JCavendish, JCardSharp, JMadness, JVampire, JHologram,
		JObelisk, JLuckyCat, JRamen, JCampfire, JAcrobat, JThrowback, JGlass, JFlowerPot, JSeeingDouble, JHitTheRoad,
		JDuo, JTrio, JFamily, JOrder, JTribe, JDriversLicense, JCaino, JYorick:
		if j.Ed == EdHolo || j.Ed == EdFoil {
			return 5
		}
		return 6
	case JBaseball:
		return 7
	case JPhotograph, JBloodstone, JAncient, JIdol, JTriboulet, JBaron:
		return 4 // after +Mult card effects
	}
	if j.Ed == EdPoly {
		return 5
	}
	return 2
}

// bestOrder arranges Jokers for scoring: additive before multiplying, Blueprint next to the best
// target, Brainstorm copying the leftmost.
func bestOrder(js []Joker) []int {
	idx := make([]int, 0, len(js))
	var bp, bs []int
	for i := range js {
		switch js[i].Kind {
		case JBlueprint:
			bp = append(bp, i)
		case JBrainstorm:
			bs = append(bs, i)
		default:
			idx = append(idx, i)
		}
	}
	for i := 1; i < len(idx); i++ {
		for k := i; k > 0 && jokerRank(&js[idx[k]]) < jokerRank(&js[idx[k-1]]); k-- {
			idx[k], idx[k-1] = idx[k-1], idx[k]
		}
	}
	if len(bp)+len(bs) == 0 {
		return idx
	}
	best, bv := -1, 0.0
	for p, i := range idx {
		if v := copyWorth(&js[i]); v > bv {
			bv, best = v, p
		}
	}
	if best < 0 {
		return append(append(bs, bp...), idx...)
	}
	if len(bs) > 0 { // the target goes far left, Blueprints before it
		t := idx[best]
		rest := append(append([]int(nil), idx[:best]...), idx[best+1:]...)
		out := append([]int(nil), bp...)
		out = append(out, t)
		out = append(out, rest...)
		return append(out, bs...)
	}
	out := append([]int(nil), idx[:best]...)
	out = append(out, bp...)
	return append(out, idx[best:]...)
}

func copyWorth(j *Joker) float64 {
	if jokerTable[j.Kind].NoCopy || j.Debuff {
		return 0
	}
	switch j.Kind {
	case JTriboulet, JFamily:
		return 10
	case JTrio, JOrder, JCavendish, JBaron, JIdol, JAncient:
		return 9
	case JCardSharp, JAcrobat, JDriversLicense, JBlackboard, JFlowerPot:
		return 8
	case JDuo, JTribe, JPhotograph, JSeeingDouble, JBloodstone, JBaseball:
		return 7.5
	case JConstellation, JMadness, JVampire, JHologram, JLuckyCat, JRamen, JCampfire, JGlass, JHitTheRoad, JCaino, JYorick, JObelisk:
		return 3 * j.N
	case JHangingChad, JSockAndBuskin, JHack, JSelzer, JDusk, JMime:
		return 5
	case JGreenJoker, JRideTheBus, JTrousers, JFlash, JRedCard, JCeremonial, JPopcorn:
		return j.N / 6
	case JStuntman:
		return 3.5
	case JFibonacci, JSmiley, JShootTheMoon, JHalf, JGrosMichel, JOnyxAgate:
		return 3
	}
	return 1.5
}
