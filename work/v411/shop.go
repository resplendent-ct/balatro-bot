package main

import (
	"fmt"
	"math"
	"sort"
)

// Shop decisions: every purchase is priced by how much it raises the estimated chance to finish.

type shopEval struct {
	b        *SearchBot
	v        *Eval
	s        *State
	h        uint64
	base     float64
	bd       build
	usd      float64 // log-value of one dollar here
	pool     []wv
	poolCost []int
	planets  []float64
	drop     []int // Jokers from the least to the most missed
}

// dropOrder ranks owned Jokers by how little the run loses without them.
func (x *shopEval) dropOrder() []int {
	if x.drop != nil {
		return x.drop
	}
	s := x.s
	var v []float64
	x.drop = []int{}
	for i := range s.Jokers {
		if s.Jokers[i].Eternal {
			continue
		}
		g := x.with(func(t *State) {
			t.Jokers = append(t.Jokers[:i:i], t.Jokers[i+1:]...)
			t.Money += s.Jokers[i].SellValue()
		}, 0)
		k := len(v)
		v, x.drop = append(v, 0), append(x.drop, 0)
		for k > 0 && v[k-1] < g {
			v[k], x.drop[k] = v[k-1], x.drop[k-1]
			k--
		}
		v[k], x.drop[k] = g, i
	}
	return x.drop
}

func (b *SearchBot) shopContext(s *State) *shopEval {
	x := &shopEval{b: b, s: s, h: deckHash(s)}
	if b.ev == nil || b.evRound != s.Round || len(b.ev.cache) > 60 {
		// sample deals stay the same for a whole shop visit, so options compare fairly
		b.ev = &Eval{p: &b.P, seed: uint64(s.Round)*31 + 7, cache: map[dealKey]*deals{}}
		b.evRound = s.Round
	}
	x.v = b.ev
	return x
}

func (b *SearchBot) newShopEval(s *State) *shopEval {
	x := b.shopContext(s)
	x.base, x.bd = x.v.Value(s, x.h)
	t := *s
	t.Money -= 5
	v2, _ := x.v.Value(&t, x.h)
	x.usd = math.Max(0.0005, (x.base-v2)/5)
	return x
}

// with returns the value of the state after a change.
func (x *shopEval) with(f func(t *State), extra float64) float64 {
	t := *x.s
	t.Jokers = append([]Joker(nil), x.s.Jokers...)
	f(&t)
	v, _ := x.v.value(&t, x.h, x.b.P.Deals, extra)
	return v
}

// gainJoker is the change from adding a Joker at a price, selling the weakest when slots are full.
// sell is the Joker to sell first, or -1.
func (x *shopEval) gainJoker(j Joker, cost, tries int) (gain float64, sell int) {
	s := x.s
	j.Debuff = false
	if s.usedJ() < s.Slots || j.Ed == EdNeg {
		g := x.with(func(t *State) {
			t.Jokers = append(t.Jokers, j)
			t.Money -= cost
			t.syncTargets()
		}, 0) - x.base
		return g, -1
	}
	best, at := -1e18, -1
	for _, i := range x.dropOrder() {
		if s.Jokers[i].Ed == EdNeg {
			continue // it brings its own slot, so selling it makes no room
		}
		if tries--; tries < 0 {
			break
		}
		sv := s.Jokers[i].SellValue()
		if cost > 0 && s.Money+sv-cost < afterSaleFloor(s, i) {
			continue
		}
		g := x.with(func(t *State) {
			t.Jokers[i] = j
			t.Money += sv - cost
			t.syncTargets()
		}, 0) - x.base
		if g > best {
			best, at = g, i
		}
	}
	return best, at
}

func (x *shopEval) gainPlanet(k CKind, cost int) float64 {
	h := planetHand[k]
	return x.with(func(t *State) {
		t.Hands[h].Level++
		t.Money -= cost
		for i := range t.Jokers {
			if t.Jokers[i].Kind == JConstellation {
				t.Jokers[i].N += 0.1
			}
		}
	}, 0) - x.base
}

// logGain converts "this much log-score for good" into value.
func (x *shopEval) logGain(g float64, usd float64) float64 {
	return x.with(func(t *State) { t.Money += int(usd) }, g) - x.base
}

// deckCards is the log-score each deck-changing card adds on average, early and late in a run.
var deckCards = map[CKind][2]float64{
	TMagician: {0.10, 0.05}, TEmpress: {0.10, 0.05}, THierophant: {0.09, 0.05}, TLovers: {0.03, 0.01},
	TChariot: {0.03, 0.02}, TJustice: {0.05, 0.06}, TStrength: {0.02, 0.02}, THangedMan: {0.04, 0.04},
	TDeath: {0.045, 0.05}, XDejaVu: {0.035, 0.05}, XAura: {0.13, 0.07}, XCryptid: {0.10, 0.12},
}

// consGrowth is a rough lasting log-score gain for cards that change the deck, and dollars made.
func (x *shopEval) consGrowth(k CKind) (g, usd float64) {
	s := x.s
	t := x.b.P.Tarot
	if x.b.P.Smart > 0 { // averages measured on sample decks: antes 1 to 3, then later
		if m, ok := deckCards[k]; ok {
			g = m[0]
			if s.Ante > 3 {
				g = m[1]
			}
			if k == TMagician {
				usd = 2
			}
			return g * x.b.P.Smart, usd
		}
	}
	flush := x.bd.freq[Flush]+x.bd.freq[StraightFlush] > 1
	switch k {
	case THermit:
		return 0, math.Min(20, math.Max(0, float64(s.Money)))
	case TTemperance:
		v := 0
		for i := range s.Jokers {
			v += s.Jokers[i].SellValue()
		}
		return 0, math.Min(50, float64(v))
	case TJudgement:
		if s.usedJ() < s.Slots {
			return t * 3, 0
		}
		return 0, 0
	case THighPriestess:
		return t * 1.6, 0
	case TEmperor:
		return t * 1.4, 0
	case TWheel:
		if len(s.Jokers) > 0 {
			return t * 1.1, 0
		}
		return 0, 0
	case TFool:
		return t * 0.8, 0
	case TStar, TMoon, TSun, TWorld:
		su := map[CKind]Suit{TStar: Diamonds, TMoon: Clubs, TSun: Hearts, TWorld: Spades}[k]
		v := t * 0.35
		if flush && s.mainSuit() == su {
			v = t * 1.6
		}
		for i := range s.Jokers {
			if z, ok := suitedJoker(s.Jokers[i].Kind); ok && z == su {
				v += t * 0.7
			}
		}
		return v, 0
	case TDeath:
		return t * 1.3, 0
	case THangedMan:
		return t * 1.1, 0
	case TStrength:
		return t * 0.8, 0
	case TJustice:
		return t * 1.3, 0
	case TChariot:
		return t * 1.1, 0
	case TMagician:
		return t * 1.0, 2
	case TEmpress:
		return t * 1.0, 0
	case THierophant:
		return t * 0.8, 0
	case TLovers:
		return t * 0.4, 0
	case TDevil:
		return 0, 3
	case TTower:
		return t * 0.2, 0
	case XSoul:
		if s.usedJ() < s.Slots {
			return 0.9, 0
		}
		return 0, 0
	case XBlackHole:
		return 0.3, 0
	case XCryptid:
		return t * 2.5, 0
	case XDejaVu:
		return t * 1.8, 0
	case XAura:
		return t * 1.8, 0
	case XTrance:
		return t * 1.5, 0
	case XMedium:
		return t * 1.0, 0
	case XTalisman:
		return 0, 5
	case XImmolate:
		return t * 1.2, 20
	case XEctoplasm:
		if len(s.Jokers) == 0 {
			return 0, 0
		}
		return t * 3, 0
	case XHex:
		if len(s.Jokers) == 1 {
			return 0.35, 0
		}
		return -1, 0
	case XAnkh:
		if len(s.Jokers) == 1 && jokerTable[s.Jokers[0].Kind].Rarity > 1 {
			return 0.3, 0
		}
		return -1, 0
	case XWraith:
		if s.usedJ() < s.Slots && s.Money < 10 {
			return 0.35, -float64(s.Money)
		}
		return -1, 0
	case XSigil:
		if flush {
			return t * 3, 0
		}
		return t * 0.5, 0
	case XOuija:
		if flush {
			return -1, 0
		}
		return t * 1.5, 0
	case XGrim, XFamiliar, XIncantation:
		return t * 0.8, 0
	}
	return 0, 0
}

func (x *shopEval) gainCons(k CKind, cost int) float64 {
	if isPlanet(k) {
		return x.gainPlanet(k, cost)
	}
	g, usd := x.consGrowth(k)
	return x.with(func(t *State) { t.Money += int(usd) - cost }, g) - x.base
}

// kindGain remembers what each Joker would add to the present build.
type kindGain struct {
	key  uint64
	gain map[JokerKind]float64
	pool []JokerKind // the order in which unseen Jokers get priced
}

func (x *shopEval) buildKey() uint64 {
	s := x.s
	k := x.h ^ uint64(s.Ante)<<3 ^ uint64(s.Blind)<<9 ^ uint64(s.Boss)<<12 ^ uint64(s.HandsMax)<<20 ^ uint64(s.DiscMax)<<24 ^ uint64(s.HandSize)<<28 ^ uint64(s.Slots)<<33
	mix := func(v uint64) { k = (k ^ v) * 0x100000001B3; k ^= k >> 29 }
	for i := range s.Jokers {
		j := &s.Jokers[i]
		mix(uint64(j.Kind) | uint64(j.Ed)<<8 | uint64(j.ID)<<12)
		mix(math.Float64bits(j.N))
	}
	for t := range s.Hands {
		mix(uint64(s.Hands[t].Level))
	}
	return k
}

type wv struct{ v, w float64 }

// jokerOdds prices a spread of Jokers that could turn up, weighted by how often they do. Prices
// already found for this build are reused, so repeated rerolls sharpen the estimate.
func (x *shopEval) jokerOdds() []wv {
	if x.pool != nil {
		return x.pool
	}
	b, s := x.b, x.s
	key := x.buildKey()
	r := NewRNG(key)
	if b.kinds.key != key {
		b.kinds = kindGain{key: key, gain: map[JokerKind]float64{}}
		// shuffled within rarity, then dealt so that every prefix has a fair mix
		var by [4][]JokerKind
		for k := JokerKind(1); k < NumJ; k++ {
			if q := jokerTable[k].Rarity; q <= 3 {
				by[q] = append(by[q], k)
			}
		}
		for q := 1; q <= 3; q++ {
			for i := len(by[q]) - 1; i > 0; i-- {
				z := r.N(i + 1)
				by[q][i], by[q][z] = by[q][z], by[q][i]
			}
		}
		for i := 0; len(by[1])+len(by[2])+len(by[3]) > 0; i++ {
			q := []int{1, 1, 2, 1, 1, 2, 3}[i%7]
			if len(by[q]) == 0 {
				for q = 1; len(by[q]) == 0; q++ {
				}
			}
			b.kinds.pool = append(b.kinds.pool, by[q][0])
			by[q] = by[q][1:]
		}
	}
	n := b.P.Pool * (1 + min(3, s.Money/40))
	if s.Ante >= 8 && s.Money > 20 {
		n = b.P.Pool * 5
	}
	n = min(n, len(b.kinds.pool))
	base := len(b.kinds.gain)
	if base >= n {
		n = min(base+3, len(b.kinds.pool))
	}
	owned := map[JokerKind]bool{}
	for i := range s.Jokers {
		owned[s.Jokers[i].Kind] = true
	}
	var cnt [4]float64
	var ks []JokerKind
	for _, k := range b.kinds.pool[:n] {
		if owned[k] || (jokerTable[k].Cond && !s.jokerCond(k)) {
			b.kinds.gain[k] = 0
			continue
		}
		if _, ok := b.kinds.gain[k]; !ok {
			j := newJoker(k)
			j.Cost = s.price(jokerTable[k].Cost, EdNone)
			switch k {
			case JIdol:
				j.T, j.T2 = 14, Hearts
			case JTodoList:
				j.T = Pair
			case JMail:
				j.T = 9
			}
			g, _ := x.gainJoker(j, 0, 1)
			b.kinds.gain[k] = g
		}
		ks = append(ks, k)
		cnt[jokerTable[k].Rarity]++
	}
	x.pool = []wv{}
	share := [4]float64{0, 0.7, 0.25, 0.05}
	for _, k := range ks {
		q := jokerTable[k].Rarity
		x.pool = append(x.pool, wv{b.kinds.gain[k], share[q] / cnt[q]})
		x.poolCost = append(x.poolCost, s.price(jokerTable[k].Cost, EdNone))
	}
	return x.pool
}

// bestOf is the expected best of k draws from equally likely values, never below zero.
func bestOf(v []float64, k int) float64 {
	l := make([]wv, len(v))
	for i := range v {
		l[i] = wv{v[i], 1}
	}
	return bestOfW(l, k)
}

func bestOfW(in []wv, k int) float64 {
	if len(in) == 0 {
		return 0
	}
	s := append([]wv(nil), in...)
	sort.Slice(s, func(a, b int) bool { return s[a].v < s[b].v })
	tot := 0.0
	for i := range s {
		tot += s[i].w
	}
	e, prev, c := 0.0, 0.0, 0.0
	for i := range s {
		c += s[i].w
		p := math.Pow(c/tot, float64(k))
		e += (p - prev) * math.Max(0, s[i].v)
		prev = p
	}
	return e
}

func (x *shopEval) planetGains() []float64 {
	if x.planets != nil {
		return x.planets
	}
	var v []float64
	for k := PMercury; k <= PPluto; k++ {
		v = append(v, x.gainPlanet(k, 0))
	}
	x.planets = v
	return v
}

func (x *shopEval) consGains(lo, hi CKind) []float64 {
	var v []float64
	for k := lo; k <= hi; k++ {
		if k != XSoul && k != XBlackHole {
			v = append(v, x.gainCons(k, 0))
		}
	}
	return v
}

func (x *shopEval) gainPack(p Pack) float64 {
	n, picks := p.shown(), float64(p.picks())
	var g float64
	switch p.Kind {
	case PkBuffoon:
		g = bestOfW(x.jokerOdds(), n)
	case PkCelestial:
		v := x.planetGains()
		if x.s.Vouchers[VTelescope] {
			g = math.Max(bestOf(v, n-1), x.gainPlanet(handPlanet[x.s.mostPlayed()], 0))
		} else {
			g = bestOf(v, n)
		}
	case PkArcana:
		g = bestOf(x.consGains(TFool, TWorld), n)
	case PkSpectral:
		g = bestOf(x.consGains(XFamiliar, XCryptid), n)
	case PkStandard:
		g = x.logGain(0.03+0.008*float64(n), 0)
		if x.s.hasJ(JHologram) { // each card added is X0.25 for good
			g += x.with(func(t *State) {
				for i := range t.Jokers {
					if t.Jokers[i].Kind == JHologram {
						t.Jokers[i].N += 0.25
					}
				}
			}, 0) - x.base
		}
	}
	if picks == 2 {
		g *= 1.7
	}
	q := &x.b.P
	g *= [5]float64{PkArcana: q.PkArc, PkCelestial: q.PkCel, PkStandard: q.PkStd, PkBuffoon: q.PkBuf, PkSpectral: q.PkSpe}[p.Kind]
	return g*q.PackScale - x.usd*float64(p.Cost)
}

// gainTag prices the reward for skipping a blind.
func (x *shopEval) gainTag(t Tag) float64 {
	s := x.s
	cash := func(d int) float64 {
		return x.with(func(t *State) { t.Money += d }, 0) - x.base
	}
	switch t {
	case TagBuffoon:
		return x.gainPack(Pack{Kind: PkBuffoon, Size: 2})
	case TagCharm:
		return x.gainPack(Pack{Kind: PkArcana, Size: 2})
	case TagMeteor:
		return x.gainPack(Pack{Kind: PkCelestial, Size: 2})
	case TagEthereal:
		return x.gainPack(Pack{Kind: PkSpectral})
	case TagStandard:
		return x.gainPack(Pack{Kind: PkStandard, Size: 2})
	case TagInvestment:
		return cash(20)
	case TagEconomy:
		return cash(max(0, min(40, s.Money)))
	case TagHandy:
		return cash(s.PlayedRun)
	case TagGarbage:
		return cash(s.UnusedDisc)
	case TagSpeed:
		return cash(5 * s.Skips)
	case TagCoupon:
		return cash(10)
	case TagD6:
		return cash(8)
	case TagTopup: // two common Jokers, whichever they are
		if n := min(2, s.Slots-s.usedJ()); n > 0 {
			return bestOfW(x.jokerOdds(), 1) * float64(n) * 0.8
		}
	case TagUncommon, TagFoil, TagHolo:
		return bestOfW(x.jokerOdds(), 2)
	case TagRare:
		return bestOfW(x.jokerOdds(), 3)
	case TagNegative, TagPoly: // the first plain Joker in the shop, free
		x.jokerOdds()
		ed := EdPoly
		if t == TagNegative {
			ed = EdNeg
		}
		g, n := 0.0, 0.0
		for _, k := range x.b.kinds.pool {
			if n >= 10 {
				break
			}
			if s.hasJ(k) || jokerTable[k].Cond {
				continue
			}
			j := newJoker(k)
			j.Ed = ed
			v, _ := x.gainJoker(j, 0, 1)
			g += math.Max(0, v)
			n++
		}
		if n > 0 {
			return g / n
		}
	case TagOrbital:
		g := 0.0
		for h := HandType(0); h < 9; h++ {
			g += x.with(func(t *State) { t.Hands[h].Level += 3 }, 0) - x.base
		}
		return g / 9
	}
	return 0
}

func (x *shopEval) gainVoucher(v Voucher) float64 {
	s := x.s
	cost := s.price(10, EdNone)
	rounds := float64(3*(8-s.Ante) + 3 - s.Blind)
	if rounds < 0 {
		rounds = 0
	}
	var g float64
	switch v {
	case VGrabber, VNachoTong:
		return x.with(func(t *State) { t.HandsMax++; t.Money -= cost }, 0.03) - x.base
	case VWasteful, VRecyclomancy:
		return x.with(func(t *State) { t.DiscMax++; t.Money -= cost }, 0.02) - x.base
	case VPaintBrush, VPalette:
		return x.with(func(t *State) { t.HandSize++; t.Money -= cost }, 0.02) - x.base
	case VHieroglyph:
		return x.with(func(t *State) { t.Ante--; t.HandsMax--; t.Money -= cost }, 0) - x.base
	case VPetroglyph:
		return x.with(func(t *State) { t.Ante--; t.DiscMax--; t.Money -= cost }, 0) - x.base
	case VAntimatter:
		g = 0.6
	case VBlank:
		g = -1
	case VOverstock, VOverstockPlus:
		g = 0.018 * rounds
	case VClearance:
		g = 0.022 * rounds
	case VLiquidation:
		g = 0.028 * rounds
	case VSeedMoney:
		if s.Money >= 30 {
			g = 0.018 * rounds
		} else {
			g = 0.005 * rounds
		}
	case VMoneyTree:
		if s.Money >= 60 {
			g = 0.02 * rounds
		}
	case VCrystalBall:
		g = 0.006 * rounds
	case VTelescope:
		g = 0.012 * rounds
	case VObservatory:
		g = 0.02 * rounds
	case VTarotMerchant, VTarotTycoon:
		g = 0.005 * rounds
	case VPlanetMerchant, VPlanetTycoon:
		g = 0.009 * rounds
	case VRerollSurplus, VRerollGlut:
		g = 0.012 * rounds
	case VHone, VGlowUp:
		g = 0.008 * rounds
	case VDirectorsCut, VRetcon:
		g = 0.004 * rounds
	case VMagicTrick, VIllusion:
		g = 0.001 * rounds
	case VOmenGlobe:
		g = 0.004 * rounds
	}
	return x.with(func(t *State) { t.Money -= cost }, g*x.b.P.Voucher) - x.base
}

func (b *SearchBot) actShop(s *State) Action {
	// consumables that work without cards on the table
	for i := range s.Cons {
		k := s.Cons[i].Kind
		if !needsHand(k) && b.wantUse(s, k) && s.CanUse(k, nil) {
			return Action{Kind: AUse, Idx: i}
		}
	}
	x := b.newShopEval(s)
	best := Action{Kind: ANextRound}
	bg := b.P.MinGain
	sell := -1
	consider := func(g float64, a Action, sj int) {
		b.say("      %-34s %+.3f", a.Why, g)
		if g > bg {
			bg, best, sell = g, a, sj
		}
	}
	for i := range s.Shop {
		it := s.Shop[i]
		switch it.Kind {
		case ItJoker:
			g, at := x.gainJoker(it.Joker, it.Cost, 5)
			if at < 0 && it.Cost > s.Money-s.debtFloor() {
				continue
			}
			if g > -1e17 {
				why := "buy " + it.Joker.Name()
				if at >= 0 {
					why += " for " + s.Jokers[at].Name()
				}
				consider(g, Action{Kind: ABuy, Idx: i, Why: why}, at)
			}
		case ItCons:
			if it.Cost > s.Money-s.debtFloor() || s.usedC() >= s.CSlots {
				continue
			}
			consider(x.gainCons(it.Cons, it.Cost), Action{Kind: ABuy, Idx: i, Why: "buy " + cKeys[it.Cons]}, -1)
		case ItCard:
			if it.Cost <= s.Money {
				consider(x.logGain(0.02, -float64(it.Cost)), Action{Kind: ABuy, Idx: i, Why: "buy " + it.Card.String()}, -1)
			}
		}
	}
	for i, v := range s.ShopV {
		if s.price(10, EdNone) <= s.Money-s.debtFloor() {
			consider(x.gainVoucher(v), Action{Kind: ABuyVoucher, Idx: i, Why: vKeys[v]}, -1)
		}
	}
	for i, p := range s.Packs {
		if !p.Sold && p.Cost <= s.Money-s.debtFloor() {
			consider(x.gainPack(p), Action{Kind: ABuyPack, Idx: i, Why: p.String()}, -1)
		}
	}
	rc := s.RerollCost
	if s.FreeRolls > 0 {
		rc = 0
	}
	if rc <= s.Money && s.Rerolls < 25 {
		odds := x.jokerOdds()
		// a slot shows a Joker 71% of the time, else mostly a planet or tarot
		var v []wv
		for i := range odds {
			c := x.poolCost[i]
			if c > s.Money-rc+3 {
				continue
			}
			v = append(v, wv{odds[i].v - x.usd*float64(c), odds[i].w * 0.71})
		}
		if s.usedC() < s.CSlots {
			for _, g := range x.planetGains() {
				v = append(v, wv{g - x.usd*3, 0.14 / 9})
			}
			v = append(v, wv{0, 0.15})
		} else {
			v = append(v, wv{0, 0.29})
		}
		g := bestOfW(v, s.shopSize())*b.P.Reroll - x.usd*float64(rc)
		consider(g, Action{Kind: AReroll, Why: fmt.Sprintf("reroll $%d", rc)}, -1)
	}
	if best.Kind == ANextRound && b.P.Panic > 0 {
		if a, ok := b.rescue(s, x, rc); ok {
			return a
		}
	}
	if best.Kind == ANextRound {
		if i := b.sellSpare(s, x); i >= 0 {
			return Action{Kind: ASellJoker, Idx: i, Why: "worth more as money"}
		}
		if a, ok := b.arrange(s, true); ok {
			return a
		}
		return best
	}
	if sell >= 0 {
		b.queue = append(b.queue, best)
		return Action{Kind: ASellJoker, Idx: sell, Why: "make room"}
	}
	return best
}

// chance is the estimated probability to clear the very next blind with this build.
func (x *shopEval) chance(s *State) float64 {
	c := x.v.core(s, x.h, x.b.P.Deals)
	if s.Blind == 2 {
		return passProb(c.atBoss, math.Log(s.needFor(s.Ante, 2, s.Boss))+c.bossCut, 0.45)
	}
	return passProb(c.now.lnT, math.Log(s.needFor(s.Ante, s.Blind, BNone)), 0.45)
}

// rescue spends money that the usual rules would keep when the next blind is likely to end the run:
// dollars are worth nothing after a loss.
func (b *SearchBot) rescue(s *State, x *shopEval, rc int) (Action, bool) {
	now := x.chance(s)
	if now >= b.P.Panic {
		return Action{}, false
	}
	best, top, sell := Action{}, now+b.P.PanicGain, -1
	try := func(a Action, sj int, f func(t *State)) {
		t := *s
		t.Jokers = append([]Joker(nil), s.Jokers...)
		f(&t)
		if q := x.chance(&t); q > top {
			best, top, sell = a, q, sj
		}
	}
	for i := range s.Shop {
		it := s.Shop[i]
		switch {
		case it.Kind == ItJoker:
			a := Action{Kind: ABuy, Idx: i, Why: "rescue with " + it.Joker.Name()}
			if (s.usedJ() < s.Slots || it.Joker.Ed == EdNeg) && it.Cost <= s.Money-s.debtFloor() {
				try(a, -1, func(t *State) { t.Jokers = append(t.Jokers, it.Joker); t.syncTargets() })
			} else if s.usedJ() >= s.Slots {
				for k := range s.Jokers {
					if o := &s.Jokers[k]; !o.Eternal && o.Ed != EdNeg && it.Cost <= s.Money+o.SellValue()-s.debtFloor() {
						try(a, k, func(t *State) { t.Jokers[k] = it.Joker; t.syncTargets() })
					}
				}
			}
		case it.Kind == ItCons && isPlanet(it.Cons) && it.Cost <= s.Money-s.debtFloor() && s.usedC() < s.CSlots:
			try(Action{Kind: ABuy, Idx: i, Why: "rescue with " + cKeys[it.Cons]}, -1, func(t *State) { t.Hands[planetHand[it.Cons]].Level++ })
		}
	}
	if best.Kind == ABuy {
		b.say("      rescue: chance %.2f to %.2f", now, top)
		if sell >= 0 {
			b.queue = append(b.queue, best)
			return Action{Kind: ASellJoker, Idx: sell, Why: "make room"}, true
		}
		return best, true
	}
	for i, p := range s.Packs {
		if !p.Sold && p.Cost <= s.Money && (p.Kind == PkBuffoon || p.Kind == PkCelestial) {
			return Action{Kind: ABuyPack, Idx: i, Why: "rescue with " + p.String()}, true
		}
	}
	if rc <= s.Money-3 && s.Rerolls < 25 {
		return Action{Kind: AReroll, Why: fmt.Sprintf("rescue reroll $%d", rc)}, true
	}
	return Action{}, false
}

// sellSpare finds a Joker whose sale raises the outlook.
func (b *SearchBot) sellSpare(s *State, x *shopEval) int {
	at, bg := -1, 0.02
	for i := range s.Jokers {
		j := &s.Jokers[i]
		if j.Eternal {
			continue
		}
		g := x.with(func(t *State) {
			t.Jokers = append(t.Jokers[:i:i], t.Jokers[i+1:]...)
			t.Money += j.SellValue()
		}, 0) - x.base
		if j.Kind == JInvisible && j.N >= 2 {
			g += 0.5
		}
		if g > bg {
			bg, at = g, i
		}
	}
	return at
}

func (b *SearchBot) actPack(s *State) Action {
	x := b.newShopEval(s)
	bi, bg := -1, 0.0
	var bt []int
	sell := -1
	for i, it := range s.PackItems {
		g := -1.0
		var t []int
		at := -1
		switch it.Kind {
		case ItJoker:
			g, at = x.gainJoker(it.Joker, 0, 5)
		case ItCard:
			c := it.Card
			e := s.NewEnv(0, 0)
			g = (deckWorth(e, &c, s.mainHand()) - 25) / 1000
			if s.hasJ(JHologram) {
				g += 0.1
			}
		case ItCons:
			if it.Cons == XImmolate && len(s.Hand) < 7 {
				continue
			}
			lg := math.NaN()
			if _, ok := cTargets[it.Cons]; ok {
				t, lg, ok = b.bestTargets(s, it.Cons)
				if !ok {
					continue
				}
			}
			if !s.CanUse(it.Cons, t) {
				continue
			}
			if math.IsNaN(lg) || it.Cons == TDevil || it.Cons == XTalisman || it.Cons == XTrance || it.Cons == XMedium {
				g = x.gainCons(it.Cons, 0)
			} else {
				usd := 0.0
				if it.Cons == TMagician {
					usd = 2
				}
				g = x.logGain(lg, usd)
			}
		}
		b.say("      pick %-28s %+.3f", it.String(), g)
		if g > bg {
			bi, bg, bt, sell = i, g, t, at
		}
	}
	if bi < 0 {
		return Action{Kind: ASkipPack}
	}
	a := Action{Kind: APick, Idx: bi, Cards: bt}
	if sell >= 0 {
		b.queue = append(b.queue, a)
		return Action{Kind: ASellJoker, Idx: sell, Why: "make room"}
	}
	return a
}
