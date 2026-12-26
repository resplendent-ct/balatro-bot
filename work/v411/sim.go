package main

import (
	"fmt"
	"math"
)

// Sim plays the game's rules. It is written from the published rules and shares no code with the game.
type Sim struct {
	State
	rng      *RNG
	nextID   int32
	bossUsed [NumBoss]int
	lastHand HandType
	playFlag bool
	Log      func(string)
	Stats    RunStats
}

type RunStats struct {
	Best    float64
	LostTo  string
	LostBy  float64
	HandUse [NumHands]int
	Actions int
}

func NewSim(seed uint64, deck Deck, stake int) *Sim {
	g := &Sim{rng: NewRNG(seed)}
	s := &g.State
	s.Deck, s.Stake = deck, stake
	s.Ante, s.Money, s.Slots, s.CSlots = 1, 4, 5, 2
	s.HandsMax, s.DiscMax, s.HandSize = 4, 3, 8
	s.Mouth = -1
	for i := range s.Hands {
		s.Hands[i].Level = 1
	}
	for su := Suit(0); su < 4; su++ {
		for r := uint8(2); r <= 14; r++ {
			if deck == DAbandoned && r >= 11 && r <= 13 {
				continue
			}
			c := Card{Rank: r, Suit: su}
			if deck == DCheckered {
				c.Suit = su & 1 // spades and hearts only
			}
			if deck == DErratic {
				c.Rank, c.Suit = uint8(2+g.rng.N(13)), Suit(g.rng.N(4))
			}
			g.addToDraw(c)
		}
	}
	s.StartDeck = len(s.Draw)
	switch deck {
	case DRed:
		s.DiscMax++
	case DBlue:
		s.HandsMax++
	case DYellow:
		s.Money += 10
	case DBlack:
		s.Slots++
		s.HandsMax--
	case DMagic:
		s.Vouchers[VCrystalBall] = true
		s.CSlots++
		g.addCons(TFool)
		g.addCons(TFool)
	case DNebula:
		s.Vouchers[VTelescope] = true
		s.CSlots--
	case DGhost:
		g.addCons(XHex)
	case DZodiac:
		s.Vouchers[VTarotMerchant] = true
		s.Vouchers[VPlanetMerchant] = true
		s.Vouchers[VOverstock] = true
	case DPainted:
		s.HandSize += 2
		s.Slots--
	}
	if stake >= 4 {
		s.DiscMax--
	}
	g.newAnte()
	g.newTargets()
	s.Phase = PhBlind
	return g
}

func (g *Sim) log(f string, a ...any) {
	if g.Log != nil {
		g.Log(fmt.Sprintf(f, a...))
	}
}

func (g *Sim) id() int32 { g.nextID++; return g.nextID }

func (g *Sim) addToDraw(c Card) {
	c.ID = g.id()
	g.Draw = append(g.Draw, c)
}

func (g *Sim) addCons(k CKind) bool {
	if g.usedC() >= g.CSlots {
		return false
	}
	g.Cons = append(g.Cons, Consumable{Kind: k, ID: g.id(), Cost: g.price(consBase(k), EdNone)})
	return true
}

func consBase(k CKind) int {
	if isSpectral(k) {
		return 4
	}
	return 3
}

func (g *Sim) newAnte() {
	s := &g.State
	s.Boss = g.rollBoss()
	s.BossOff = false
	s.BossRolls = 0
	for i := 0; i < 2; i++ {
		for {
			t := Tag(1 + g.rng.N(int(NumTag)-1))
			if tagMinAnte(t) <= s.Ante {
				s.Tags[i] = t
				break
			}
		}
	}
	for _, p := range [][]Card{s.Hand, s.Draw, s.Gone} {
		for i := range p {
			p[i].Played = false
		}
	}
	s.ShopV = nil
	if v := g.rollVoucher(); v != VNone {
		s.ShopV = []Voucher{v}
	}
}

func (g *Sim) rollBoss() Boss {
	fin := g.Ante%8 == 0 && g.Ante > 0
	best := 1 << 30
	var pool []Boss
	for b := Boss(1); b < NumBoss; b++ {
		if (b >= BAmber) != fin || (!fin && bosses[b].Min > g.Ante && bosses[b].Min > 1) {
			continue
		}
		u := g.bossUsed[b]
		if u < best {
			best, pool = u, pool[:0]
		}
		if u == best {
			pool = append(pool, b)
		}
	}
	b := pool[g.rng.N(len(pool))]
	g.bossUsed[b]++
	return b
}

func (g *Sim) rollVoucher() Voucher {
	var pool []Voucher
	for v := Voucher(1); v < NumV; v++ {
		if g.Vouchers[v] || (v%2 == 0 && !g.Vouchers[v-1]) {
			continue
		}
		dup := false
		for _, o := range g.ShopV {
			dup = dup || o == v
		}
		if !dup {
			pool = append(pool, v)
		}
	}
	if len(pool) == 0 {
		return VNone
	}
	return pool[g.rng.N(len(pool))]
}

func (g *Sim) newTargets() {
	s := &g.State
	d := s.fullDeck()
	pick := func() Card {
		for t := 0; t < 50 && len(d) > 0; t++ {
			c := d[g.rng.N(len(d))]
			if c.Enh != EStone {
				return c
			}
		}
		return Card{Rank: 14, Suit: Spades}
	}
	c := pick()
	s.IdolR, s.IdolS = c.Rank, c.Suit
	s.MailR = pick().Rank
	s.CastleS = pick().Suit
	old := s.AncientS
	for s.AncientS == old {
		s.AncientS = Suit(g.rng.N(4))
	}
	for i := range s.Jokers {
		if s.Jokers[i].Kind == JTodoList {
			g.rollTodo(&s.Jokers[i])
		}
	}
	s.syncTargets()
}

func (g *Sim) rollTodo(j *Joker) {
	for {
		t := HandType(g.rng.N(int(NumHands)))
		if t != j.T && (t < FiveKind || g.Hands[t].Played > 0) {
			j.T = t
			return
		}
	}
}

// ---------------------------------------------------------------- pools

func (g *Sim) ownsJ(k JokerKind) bool {
	for i := range g.Jokers {
		if g.Jokers[i].Kind == k {
			return true
		}
	}
	return false
}

func (g *Sim) rollJokerKind(rarity int) JokerKind {
	if rarity == 0 {
		f := g.rng.F()
		rarity = 1
		if f > 0.95 {
			rarity = 3
		} else if f > 0.7 {
			rarity = 2
		}
	}
	show := g.hasJ(JRingMaster)
	var pool [70]JokerKind
	n := 0
	for k := JokerKind(1); k < NumJ; k++ {
		if jokerTable[k].Rarity != rarity || (!show && (g.ownsJ(k) || g.onOffer(k))) {
			continue
		}
		if jokerTable[k].Cond && !g.jokerCond(k) {
			continue
		}
		pool[n] = k
		n++
	}
	if n == 0 {
		return JJoker
	}
	return pool[g.rng.N(n)]
}

func (g *Sim) onOffer(k JokerKind) bool {
	for i := range g.Shop {
		if g.Shop[i].Kind == ItJoker && g.Shop[i].Joker.Kind == k {
			return true
		}
	}
	for i := range g.PackItems {
		if g.PackItems[i].Kind == ItJoker && g.PackItems[i].Joker.Kind == k {
			return true
		}
	}
	return false
}

func (s *State) jokerCond(k JokerKind) bool {
	var e Enh
	switch k {
	case JCavendish:
		return s.GrosGone
	case JGrosMichel:
		return !s.GrosGone
	case JSteelJoker:
		e = ESteel
	case JStone:
		e = EStone
	case JGlass:
		e = EGlass
	case JLuckyCat:
		e = ELucky
	case JTicket:
		e = EGold
	default:
		return true
	}
	for _, p := range [3][]Card{s.Hand, s.Draw, s.Gone} {
		for i := range p {
			if p[i].Enh == e {
				return true
			}
		}
	}
	return false
}

func (s *State) edMult() float64 {
	switch {
	case s.Vouchers[VGlowUp]:
		return 4
	case s.Vouchers[VHone]:
		return 2
	}
	return 1
}

func (g *Sim) rollEdition(mod float64, noNeg bool) Edition {
	f := g.rng.F()
	r := g.edMult()
	switch {
	case f > 1-0.003*mod && !noNeg:
		return EdNeg
	case f > 1-0.006*r*mod:
		return EdPoly
	case f > 1-0.02*r*mod:
		return EdHolo
	case f > 1-0.04*r*mod:
		return EdFoil
	}
	return EdNone
}

func (g *Sim) makeJoker(rarity int, stickers bool) Joker {
	j := newJoker(g.rollJokerKind(rarity))
	j.ID = g.id()
	if stickers {
		f := g.rng.F()
		info := jokerTable[j.Kind]
		if g.Stake >= 3 && f > 0.7 && !info.NoEternal {
			j.Eternal = true
		} else if g.Stake >= 6 && f > 0.4 && f <= 0.7 && !info.NoPerish {
			j.Perish = 5
		}
		if g.Stake >= 7 && g.rng.F() > 0.7 {
			j.Rental = true
		}
	}
	j.Ed = g.rollEdition(1, false)
	j.Cost = g.price(jokerTable[j.Kind].Cost, j.Ed)
	if j.Rental {
		j.Cost = 1
	}
	if j.Kind == JTodoList {
		g.rollTodo(&j)
	}
	return j
}

func (g *Sim) rollCons(lo, hi CKind) CKind {
	show := g.hasJ(JRingMaster)
	var pool [24]CKind
	n := 0
	for k := lo; k <= hi; k++ {
		if k == XSoul || k == XBlackHole {
			continue
		}
		if isPlanet(k) && planetHand[k] >= FiveKind && g.Hands[planetHand[k]].Played == 0 {
			continue
		}
		if !show {
			dup := false
			for i := range g.Cons {
				dup = dup || g.Cons[i].Kind == k
			}
			for i := range g.Shop {
				dup = dup || (g.Shop[i].Kind == ItCons && g.Shop[i].Cons == k)
			}
			for i := range g.PackItems {
				dup = dup || (g.PackItems[i].Kind == ItCons && g.PackItems[i].Cons == k)
			}
			if dup {
				continue
			}
		}
		pool[n] = k
		n++
	}
	if n == 0 {
		if lo == PMercury {
			return PPluto
		}
		return TStrength
	}
	return pool[g.rng.N(n)]
}

func (g *Sim) rollCard(enhP, sealP, edMod float64) Card {
	c := Card{Rank: uint8(2 + g.rng.N(13)), Suit: Suit(g.rng.N(4)), ID: g.id()}
	if g.rng.P(enhP) {
		c.Enh = Enh(1 + g.rng.N(8))
	}
	if edMod > 0 {
		c.Ed = g.rollEdition(edMod, true)
	}
	if g.rng.P(sealP) {
		c.Seal = Seal(1 + g.rng.N(4))
	}
	return c
}

// ---------------------------------------------------------------- shop

func (g *Sim) shopItem() Item {
	s := &g.State
	jr, tr, pr, sr, cr := 20.0, 4.0, 4.0, 0.0, 0.0
	if s.Vouchers[VTarotMerchant] {
		tr = 9.6
	}
	if s.Vouchers[VTarotTycoon] {
		tr = 32
	}
	if s.Vouchers[VPlanetMerchant] {
		pr = 9.6
	}
	if s.Vouchers[VPlanetTycoon] {
		pr = 32
	}
	if s.Deck == DGhost {
		sr = 2
	}
	if s.Vouchers[VMagicTrick] {
		cr = 4
	}
	f := g.rng.F() * (jr + tr + pr + sr + cr)
	switch {
	case f < jr:
		j := g.makeJoker(0, true)
		return Item{Kind: ItJoker, Joker: j, Cost: j.Cost}
	case f < jr+tr:
		return g.consItem(TFool, TWorld)
	case f < jr+tr+pr:
		return g.consItem(PMercury, PEris)
	case f < jr+tr+pr+sr:
		return g.consItem(XFamiliar, XCryptid)
	}
	c := g.rollCard(0, 0, 0)
	if s.Vouchers[VIllusion] {
		c = g.rollCard(0.4, 0, 0)
		if g.rng.P(0.2) {
			c.Ed = []Edition{EdFoil, EdHolo, EdPoly}[g.rng.N(3)]
		}
	}
	return Item{Kind: ItCard, Card: c, Cost: s.price(1, c.Ed)}
}

func (g *Sim) consItem(lo, hi CKind) Item {
	k := g.rollCons(lo, hi)
	cost := g.price(consBase(k), EdNone)
	if isPlanet(k) && g.hasJ(JAstronomer) {
		cost = 0
	}
	return Item{Kind: ItCons, Cons: k, Cost: cost}
}

func (s *State) shopSize() int {
	n := 2
	if s.Vouchers[VOverstock] {
		n++
	}
	if s.Vouchers[VOverstockPlus] {
		n++
	}
	return n
}

func (g *Sim) fillShop() {
	for len(g.Shop) < g.shopSize() {
		g.Shop = append(g.Shop, g.shopItem())
	}
}

func (g *Sim) rollPack(first bool) Pack {
	if first {
		return Pack{Kind: PkBuffoon, Cost: g.price(4, EdNone)}
	}
	w := [5][3]float64{{4, 2, 0.5}, {4, 2, 0.5}, {4, 2, 0.5}, {1.2, 0.6, 0.15}, {0.6, 0.3, 0.07}}
	f := g.rng.F() * 22.42
	for k := range w {
		for z := range w[k] {
			f -= w[k][z]
			if f < 0 {
				p := Pack{Kind: PackKind(k), Size: uint8(z), Cost: g.price(4+2*z, EdNone)}
				if k == int(PkCelestial) && g.hasJ(JAstronomer) {
					p.Cost = 0
				}
				return p
			}
		}
	}
	return Pack{Kind: PkStandard, Cost: g.price(4, EdNone)}
}

func (g *Sim) takeTag(t Tag) bool {
	for i, p := range g.Pending {
		if p == t {
			g.Pending = append(g.Pending[:i:i], g.Pending[i+1:]...)
			return true
		}
	}
	return false
}

func (g *Sim) openShop() {
	s := &g.State
	s.Phase = PhShop
	s.Shop = s.Shop[:0]
	s.Rerolls = 0
	s.FreeRolls = s.countJ(JChaos)
	s.RerollCost = s.baseReroll()
	if g.takeTag(TagD6) {
		s.RerollCost = 0
	}
	for g.takeTag(TagVoucher) {
		if v := g.rollVoucher(); v != VNone {
			s.ShopV = append(s.ShopV, v)
		}
	}
	for len(s.Shop) < s.shopSize() {
		if g.takeTag(TagUncommon) {
			j := g.makeJoker(2, true)
			s.Shop = append(s.Shop, Item{Kind: ItJoker, Joker: j})
		} else if g.takeTag(TagRare) {
			j := g.makeJoker(3, true)
			s.Shop = append(s.Shop, Item{Kind: ItJoker, Joker: j})
		} else {
			s.Shop = append(s.Shop, g.shopItem())
		}
	}
	g.editionTags()
	s.Packs = s.Packs[:0]
	s.Packs = append(s.Packs, g.rollPack(s.Round == 1), g.rollPack(false))
	if g.takeTag(TagCoupon) {
		for i := range s.Shop {
			s.Shop[i].Cost = 0
		}
		for i := range s.Packs {
			s.Packs[i].Cost = 0
		}
	}
	g.log("  shop: $%d  %s", s.Money, g.shopText())
}

func (g *Sim) editionTags() {
	for _, t := range [4][2]uint8{{TagNegative, EdNeg}, {TagFoil, EdFoil}, {TagHolo, EdHolo}, {TagPoly, EdPoly}} {
		for i := range g.Shop {
			it := &g.Shop[i]
			if it.Kind == ItJoker && it.Joker.Ed == EdNone && g.takeTag(t[0]) {
				it.Joker.Ed = t[1]
				it.Joker.Cost = g.price(jokerTable[it.Joker.Kind].Cost, t[1])
				it.Cost = 0
			}
		}
	}
}

func (g *Sim) shopText() string {
	t := ""
	for _, it := range g.Shop {
		t += "[" + it.String() + fmt.Sprintf(" $%d] ", it.Cost)
	}
	for _, v := range g.ShopV {
		t += "[" + vKeys[v] + "] "
	}
	for _, p := range g.Packs {
		if !p.Sold {
			t += "(" + p.String() + ") "
		}
	}
	return t
}

func (it Item) String() string {
	switch it.Kind {
	case ItJoker:
		return it.Joker.Name()
	case ItCons:
		return cKeys[it.Cons]
	}
	return it.Card.String()
}

func (s *State) baseReroll() int {
	c := 5
	if s.Vouchers[VRerollSurplus] {
		c -= 2
	}
	if s.Vouchers[VRerollGlut] {
		c -= 2
	}
	return c
}

// ---------------------------------------------------------------- rounds

func (g *Sim) spawnJoker(rarity int) bool {
	if g.usedJ() >= g.Slots {
		return false
	}
	g.Jokers = append(g.Jokers, g.makeJoker(rarity, false))
	g.syncTargets()
	return true
}

func (g *Sim) removeJoker(i int) {
	g.Jokers = append(g.Jokers[:i:i], g.Jokers[i+1:]...)
}

func (g *Sim) effKinds() []JokerKind { // resolved abilities, left to right
	eff := make([]int8, len(g.Jokers))
	resolveCopies(g.Jokers, eff)
	out := make([]JokerKind, len(eff))
	for i, e := range eff {
		if e >= 0 {
			out[i] = g.Jokers[e].Kind
		}
	}
	return out
}

func (g *Sim) startRound() {
	s := &g.State
	s.Round++
	s.Phase = PhHand
	s.Draw = s.fullDeck()
	s.Hand, s.Gone = nil, nil
	for i := range s.Draw {
		s.Draw[i].Debuff, s.Draw[i].Down, s.Draw[i].Forced = false, false, false
	}
	s.Chips = 0
	s.Mouth = -1
	s.PlayedRound, s.DiscUsed = 0, 0
	for i := range s.Hands {
		s.Hands[i].PlayedRound = 0
	}
	s.HandSizeRound = 0
	for g.takeTag(TagJuggle) {
		s.HandSizeRound += 3
	}
	s.Need = s.needFor(s.Ante, s.Blind, s.Boss)
	if s.Blind != 2 {
		s.Need = s.needFor(s.Ante, s.Blind, BNone)
	}
	s.HandsLeft, s.DiscLeft = s.roundHands(), s.roundDisc()
	// Jokers that act when the blind is selected
	kinds := g.effKinds()
	ids := make([]int32, len(s.Jokers))
	for i := range ids {
		ids[i] = s.Jokers[i].ID
	}
	find := func(id int32) int {
		for i := range s.Jokers {
			if s.Jokers[i].ID == id {
				return i
			}
		}
		return -1
	}
	for x, k := range kinds {
		at := find(ids[x])
		if at < 0 {
			continue
		}
		switch k {
		case JBurglar:
			s.HandsLeft += 3
			s.DiscLeft = 0
		case JMarble:
			g.addToDraw(Card{Rank: 14, Suit: Suit(g.rng.N(4)), Enh: EStone})
			g.cardAdded(1)
		case JRiffRaff:
			g.spawnJoker(1)
			g.spawnJoker(1)
		case JCartomancer:
			g.addTarot()
		case JCeremonial:
			if s.Jokers[at].Kind == JCeremonial && at+1 < len(s.Jokers) && !s.Jokers[at+1].Eternal {
				s.Jokers[at].N += 2 * float64(s.Jokers[at+1].SellValue())
				g.removeJoker(at + 1)
			}
		case JMadness:
			if s.Jokers[at].Kind == JMadness && s.Blind != 2 {
				s.Jokers[at].N += 0.5
				var c []int
				for i := range s.Jokers {
					if i != at && !s.Jokers[i].Eternal {
						c = append(c, i)
					}
				}
				if len(c) > 0 {
					g.removeJoker(c[g.rng.N(len(c))])
				}
			}
		}
	}
	s.JHidden = false
	switch s.boss() {
	case BWater:
		s.DiscLeft = 0
	case BNeedle:
		s.HandsLeft = 1
	case BAmber:
		s.JHidden = true
		for i := len(s.Jokers) - 1; i > 0; i-- {
			k := g.rng.N(i + 1)
			s.Jokers[i], s.Jokers[k] = s.Jokers[k], s.Jokers[i]
		}
	}
	g.setDebuffs()
	g.drawUp(true)
	for _, k := range g.effKinds() {
		if k == JCertificate {
			c := g.rollCard(0, 0, 0)
			c.Seal = Seal(1 + g.rng.N(4))
			s.Hand = append(s.Hand, c)
			g.cardAdded(1)
		}
	}
	g.setDebuffs()
	g.log("ante %d %s: need %.0f, $%d, jokers: %s", s.Ante, s.blindName(), s.Need, s.Money, s.jokerText())
	if len(s.Hand) == 0 {
		g.lose()
	}
}

func (s *State) blindName() string {
	return [3]string{"Small Blind", "Big Blind", bosses[s.Boss].Name}[s.Blind]
}

func (s *State) jokerText() string {
	t := ""
	for i := range s.Jokers {
		if i > 0 {
			t += ", "
		}
		t += s.Jokers[i].Name()
		if s.Jokers[i].N != 0 {
			t += fmt.Sprintf(" %.4g", s.Jokers[i].N)
		}
	}
	return t
}

func (g *Sim) setDebuffs() {
	b := g.boss()
	for _, p := range [3][]Card{g.Hand, g.Draw, g.Gone} {
		for i := range p {
			p[i].Debuff = bossDebuffs(b, &p[i], g.hasJ(JPareidolia), g.hasJ(JSmeared))
			if b != BCerulean {
				p[i].Forced = false
			}
		}
	}
}

func bossDebuffs(b Boss, c *Card, pareidolia, smeared bool) bool {
	su := func(s Suit) bool {
		d := *c
		d.Debuff = false
		return flushSuit(&d, s, smeared)
	}
	switch b {
	case BClub:
		return su(Clubs)
	case BGoad:
		return su(Spades)
	case BWindow:
		return su(Diamonds)
	case BHead:
		return su(Hearts)
	case BPlant:
		return pareidolia || (c.Enh != EStone && c.Rank >= 11 && c.Rank <= 13)
	case BPillar:
		return c.Played
	case BVerdant:
		return true
	}
	return false
}

func (g *Sim) drawUp(first bool) {
	s := &g.State
	n := s.curHandSize() - len(s.Hand)
	b := s.boss()
	if b == BSerpent && !first {
		n = 3
	}
	pareid := s.hasJ(JPareidolia)
	for ; n > 0 && len(s.Draw) > 0; n-- {
		i := g.rng.N(len(s.Draw))
		c := s.Draw[i]
		s.Draw[i] = s.Draw[len(s.Draw)-1]
		s.Draw = s.Draw[:len(s.Draw)-1]
		switch b {
		case BHouse:
			c.Down = first
		case BWheel:
			c.Down = g.rng.P(1.0 / 7)
		case BFish:
			c.Down = s.PlayedRound > 0 && g.lastWasPlay()
		case BMark:
			c.Down = pareid || (c.Enh != EStone && c.Rank >= 11 && c.Rank <= 13)
		}
		s.Hand = append(s.Hand, c)
	}
	if b == BCerulean && len(s.Hand) > 0 {
		any := false
		for i := range s.Hand {
			any = any || s.Hand[i].Forced
		}
		if !any {
			s.Hand[g.rng.N(len(s.Hand))].Forced = true
		}
	}
	if b == BCrimson && len(s.Jokers) > 0 && (first || g.lastWasPlay()) {
		var c []int
		for i := range s.Jokers {
			if !s.Jokers[i].Debuff || len(s.Jokers) < 2 {
				c = append(c, i)
			}
		}
		for i := range s.Jokers {
			s.Jokers[i].Debuff = false
		}
		if len(c) > 0 {
			s.Jokers[c[g.rng.N(len(c))]].Debuff = true
		}
	}
}

func (g *Sim) lastWasPlay() bool { return g.playFlag }

func (g *Sim) addTarot() bool {
	if g.usedC() >= g.CSlots {
		return false
	}
	return g.addCons(g.rollCons(TFool, TWorld))
}

func (g *Sim) cardAdded(n int) {
	for i := range g.Jokers {
		if g.Jokers[i].Kind == JHologram && !g.Jokers[i].Debuff {
			g.Jokers[i].N += 0.25 * float64(n)
		}
	}
}

// cardsDestroyed updates the Jokers that watch for destroyed cards.
func (g *Sim) cardsDestroyed(cs []Card, byGlass bool) {
	for i := range g.Jokers {
		j := &g.Jokers[i]
		if j.Debuff {
			continue
		}
		for _, c := range cs {
			if j.Kind == JCaino && c.Enh != EStone && ((c.Rank >= 11 && c.Rank <= 13) || g.hasJ(JPareidolia)) {
				j.N++
			}
			if j.Kind == JGlass && c.Enh == EGlass && !byGlass {
				j.N += 0.75
			}
		}
	}
}

func (g *Sim) splitHand(idx []int) (sel, rest []Card, err error) {
	var used [64]bool
	for _, i := range idx {
		if i < 0 || i >= len(g.Hand) || used[i] {
			return nil, nil, fmt.Errorf("bad card index %d of %d", i, len(g.Hand))
		}
		used[i] = true
		sel = append(sel, g.Hand[i])
	}
	for i, c := range g.Hand {
		if !used[i] {
			if c.Forced {
				return nil, nil, fmt.Errorf("forced card not selected")
			}
			rest = append(rest, c)
		}
	}
	return
}

func (g *Sim) play(idx []int) error {
	s := &g.State
	if len(idx) < 1 || len(idx) > 5 {
		return fmt.Errorf("play needs 1-5 cards")
	}
	played, held, err := g.splitHand(idx)
	if err != nil {
		return err
	}
	for i := range played {
		played[i].Down, played[i].Forced = false, false
	}
	s.HandsLeft--
	b := s.boss()
	if b == BHook {
		for k := 0; k < 2 && len(held) > 0; k++ {
			i := g.rng.N(len(held))
			g.onDiscard([]Card{held[i]}, false)
			s.Gone = append(s.Gone, held[i])
			held = append(held[:i:i], held[i+1:]...)
		}
	}
	// DNA and Sixth Sense look at the round's first hand when it is a single card
	var extra []Card
	kinds := g.effKinds()
	sixth := false
	if s.PlayedRound == 0 && len(played) == 1 {
		for _, k := range kinds {
			if k == JDna {
				c := played[0]
				c.ID = g.id()
				extra = append(extra, c)
				g.cardAdded(1)
			}
			if k == JSixthSense && played[0].Rank == 6 && played[0].Enh != EStone {
				sixth = true
			}
		}
	}
	env := s.NewEnv(s.HandsLeft, s.DiscLeft)
	var out Out
	pts := env.Score(played, append(held[:len(held):len(held)], extra...), g.rng, &out)
	s.Money += int(out.Money)
	s.Jokers = append(s.Jokers[:0], out.Js...)
	h := &s.Hands[out.Type]
	h.Played++
	h.PlayedRound++
	s.PlayedRun++
	s.PlayedRound++
	g.Stats.HandUse[out.Type]++
	g.lastHand = out.Type
	if !out.Zero {
		h.Level += out.LevelUp
		if b == BArm && h.Level > 1 {
			h.Level--
		}
		if b == BMouth {
			s.Mouth = int8(out.Type)
		}
		for i := 0; i < out.Tarots; i++ {
			g.addTarot()
		}
		for i := 0; i < out.Spectral; i++ {
			if s.usedC() < s.CSlots {
				g.addCons(g.rollCons(XFamiliar, XCryptid))
			}
		}
	}
	var broken []Card
	for i := range played {
		c := out.Cards[i]
		c.Played = true
		if out.Broken&(1<<i) != 0 {
			broken = append(broken, c)
			continue
		}
		if sixth {
			broken = append(broken, c)
			if s.usedC() < s.CSlots {
				g.addCons(g.rollCons(XFamiliar, XCryptid))
			}
			continue
		}
		s.Gone = append(s.Gone, c)
	}
	g.cardsDestroyed(broken, true)
	// Seltzer and Ice Cream run out
	for i := len(s.Jokers) - 1; i >= 0; i-- {
		j := &s.Jokers[i]
		if (j.Kind == JSelzer || j.Kind == JIceCream) && j.N <= 0 {
			g.removeJoker(i)
		}
	}
	s.Hand = append(held, extra...)
	s.Chips += pts
	if pts > g.Stats.Best {
		g.Stats.Best = pts
	}
	g.log("    %-16s %v = %.0f x %.4g = %.0f  (%.0f/%.0f)", handNames[out.Type], played, out.Chips, out.Mult, pts, s.Chips, s.Need)
	if s.Chips >= s.Need {
		g.winRound()
		return nil
	}
	if s.HandsLeft <= 0 {
		g.checkBones()
		return nil
	}
	g.playFlag = true
	g.drawUp(false)
	g.playFlag = false
	if len(s.Hand) == 0 {
		g.checkBones()
	}
	return nil
}

func (g *Sim) checkBones() {
	if g.Chips >= g.Need*0.25 {
		for i := range g.Jokers {
			if g.Jokers[i].Kind == JMrBones && !g.Jokers[i].Debuff {
				g.removeJoker(i)
				g.winRound()
				return
			}
		}
	}
	g.lose()
}

func (g *Sim) lose() {
	g.Stats.LostTo = g.blindName()
	g.Stats.LostBy = g.Chips / g.Need
	g.Phase = PhOver
}

// onDiscard runs everything that happens when cards are discarded.
func (g *Sim) onDiscard(cs []Card, byPlayer bool) {
	s := &g.State
	faces := 0
	par := s.hasJ(JPareidolia)
	for _, c := range cs {
		if !c.Debuff && (par || (c.Enh != EStone && c.Rank >= 11 && c.Rank <= 13)) {
			faces++
		}
		if c.Seal == SPurple && !c.Debuff {
			g.addTarot()
		}
	}
	eff := make([]int8, len(s.Jokers))
	resolveCopies(s.Jokers, eff)
	sm := s.hasJ(JSmeared)
	for i := range s.Jokers {
		if eff[i] < 0 {
			continue
		}
		j := &s.Jokers[eff[i]]
		self := int(eff[i]) == i
		switch j.Kind {
		case JFaceless:
			if faces >= 3 {
				s.Money += 5
			}
		case JMail:
			for k := range cs {
				if cs[k].Rank == j.T && cs[k].Enh != EStone && !cs[k].Debuff {
					s.Money += 5
				}
			}
		case JGreenJoker:
			if self && byPlayer && j.N > 0 {
				j.N--
			}
		case JRamen:
			if self {
				j.N -= 0.01 * float64(len(cs))
			}
		case JCastle:
			if self {
				for k := range cs {
					if isSuit(&cs[k], j.T, sm) {
						j.N += 3
					}
				}
			}
		case JHitTheRoad:
			if self {
				for k := range cs {
					if cs[k].Rank == 11 && cs[k].Enh != EStone && !cs[k].Debuff {
						j.N += 0.5
					}
				}
			}
		case JYorick:
			if self {
				j.addDiscards(len(cs))
			}
		}
	}
	for i := len(s.Jokers) - 1; i >= 0; i-- {
		if s.Jokers[i].Kind == JRamen && s.Jokers[i].N <= 1.0001 {
			g.removeJoker(i)
		}
	}
}

// addDiscards counts discards for Yorick: +1 XMult every 23 cards. T holds the progress.
func (j *Joker) addDiscards(n int) {
	for ; n > 0; n-- {
		j.T++
		if j.T >= 23 {
			j.T = 0
			j.N++
		}
	}
}

func (g *Sim) discard(idx []int) error {
	s := &g.State
	if s.DiscLeft <= 0 || len(idx) < 1 || len(idx) > 5 {
		return fmt.Errorf("cannot discard %d cards with %d discards", len(idx), s.DiscLeft)
	}
	sel, held, err := g.splitHand(idx)
	if err != nil {
		return err
	}
	first := s.DiscUsed == 0
	s.DiscLeft--
	s.DiscUsed++
	for i := range sel {
		sel[i].Down, sel[i].Forced = false, false
	}
	destroyed := false
	for _, k := range g.effKinds() {
		if first && k == JBurnt {
			ht, _, _ := classify(sel, s.NewEnv(0, 0).fl)
			s.Hands[ht].Level++
		}
		if first && k == JTrading && len(sel) == 1 {
			s.Money += 3
			destroyed = true
		}
	}
	g.onDiscard(sel, true)
	if destroyed {
		g.cardsDestroyed(sel, false)
	} else {
		s.Gone = append(s.Gone, sel...)
	}
	s.Hand = held
	g.log("    discard %v", sel)
	g.drawUp(false)
	if len(s.Hand) == 0 {
		g.checkBones()
	}
	return nil
}

func (g *Sim) winRound() {
	s := &g.State
	s.Phase = PhCash
	s.JHidden = false
	boss := s.Blind == 2
	kinds := g.effKinds()
	// cards still held
	mimes := 0
	for _, k := range kinds {
		if k == JMime {
			mimes++
		}
	}
	for i := range s.Hand {
		c := &s.Hand[i]
		if c.Debuff {
			continue
		}
		reps := 1 + mimes
		if c.Seal == SRed {
			reps++
		}
		for r := 0; r < reps; r++ {
			if c.Enh == EGold {
				s.Money += 3
			}
			if c.Seal == SBlue && s.usedC() < s.CSlots {
				g.addCons(handPlanet[g.lastHand])
			}
		}
	}
	s.UnusedDisc += s.DiscLeft
	nines := 0
	for _, c := range s.fullDeck() {
		if c.Rank == 9 && c.Enh != EStone {
			nines++
		}
	}
	// money
	income := s.blindReward(s.Blind, s.Boss)
	if s.Deck == DGreen {
		income += 2*s.HandsLeft + s.DiscLeft
	} else {
		income += s.HandsLeft
	}
	moons := 0
	for _, k := range kinds {
		switch k {
		case JGolden:
			income += 4
		case JCloud9:
			income += nines
		case JSatellite:
			for p := 0; p < 12; p++ {
				if s.PlanetSeen&(1<<p) != 0 {
					income++
				}
			}
		case JDelayedGrat:
			if s.DiscUsed == 0 {
				income += 2 * s.DiscLeft
			}
		case JToTheMoon:
			moons++
		}
	}
	for i := len(s.Jokers) - 1; i >= 0; i-- {
		j := &s.Jokers[i]
		if j.Rental {
			s.Money -= 3
		}
		if j.Debuff && j.Perish <= 0 && !boss {
			continue
		}
		switch j.Kind {
		case JRocket:
			income += int(j.N)
			if boss {
				j.N += 2
			}
		case JEgg:
			j.Extra += 3
		case JGift:
			for k := range s.Jokers {
				s.Jokers[k].Extra++
			}
			for k := range s.Cons {
				s.Cons[k].Extra++
			}
		case JPopcorn:
			j.N -= 4
			if j.N <= 0 {
				g.removeJoker(i)
				continue
			}
		case JTurtleBean:
			j.N--
			if j.N <= 0 {
				g.removeJoker(i)
				continue
			}
		case JGrosMichel:
			if g.rng.P(s.oopsP(6)) {
				s.GrosGone = true
				g.removeJoker(i)
				continue
			}
		case JCavendish:
			if g.rng.P(s.oopsP(1000)) {
				g.removeJoker(i)
				continue
			}
		case JInvisible:
			j.N++
		case JHitTheRoad:
			j.N = 1
		case JCampfire:
			if boss {
				j.N = 1
			}
		}
		if j.Perish > 0 {
			j.Perish--
			if j.Perish == 0 {
				j.Debuff = true
				j.Perish = -1
			}
		}
	}
	for i := range s.Jokers {
		if s.Jokers[i].Perish != -1 {
			s.Jokers[i].Debuff = false // Crimson Heart ends
		}
	}
	if s.Deck != DGreen {
		n := s.Money / 5
		if n < 0 {
			n = 0
		}
		if n > s.interestCap() {
			n = s.interestCap()
		}
		income += n * (1 + moons)
	}
	if boss {
		for g.takeTag(TagInvestment) {
			income += 25
		}
	}
	s.Money += income
	s.Draw = s.fullDeck()
	s.Hand, s.Gone = nil, nil
	for i := range s.Draw {
		s.Draw[i].Debuff, s.Draw[i].Down, s.Draw[i].Forced = false, false, false
	}
	s.HandSizeRound = 0
	g.newTargets()
	if boss {
		if s.Ante >= 8 && !s.Won {
			s.Won = true
			if !s.Endless {
				s.Phase = PhOver
				return
			}
		}
		s.Ante++
		s.Blind = 0
		if s.Deck == DAnaglyph {
			s.Pending = append(s.Pending, TagDouble)
		}
		g.newAnte()
	} else {
		s.Blind++
	}
}

func (s *State) oopsP(n float64) float64 {
	p := 1.0
	for i := range s.Jokers {
		if s.Jokers[i].Kind == JOops && !s.Jokers[i].Debuff {
			p *= 2
		}
	}
	return math.Min(1, p/n)
}

// ---------------------------------------------------------------- tags and packs

func (g *Sim) gainTag(t Tag) {
	s := &g.State
	n := 1
	if t != TagDouble {
		for g.takeTag(TagDouble) {
			n++
		}
	}
	for ; n > 0; n-- {
		switch t {
		case TagEconomy:
			add := s.Money
			if add > 40 {
				add = 40
			}
			if add > 0 {
				s.Money += add
			}
		case TagHandy:
			s.Money += s.PlayedRun
		case TagGarbage:
			s.Money += s.UnusedDisc
		case TagSpeed:
			s.Money += 5 * s.Skips
		case TagTopup:
			g.spawnJoker(1)
			g.spawnJoker(1)
		case TagOrbital:
			s.Hands[g.rng.N(9)].Level += 3
		case TagBoss:
			s.Boss = g.rollBoss()
		case TagStandard:
			g.openPack(Pack{Kind: PkStandard, Size: 2})
		case TagCharm:
			g.openPack(Pack{Kind: PkArcana, Size: 2})
		case TagMeteor:
			g.openPack(Pack{Kind: PkCelestial, Size: 2})
		case TagBuffoon:
			g.openPack(Pack{Kind: PkBuffoon, Size: 2})
		case TagEthereal:
			g.openPack(Pack{Kind: PkSpectral, Size: 0})
		default:
			s.Pending = append(s.Pending, t)
		}
	}
}

func (g *Sim) openPack(p Pack) {
	s := &g.State
	if s.Phase == PhPack { // a doubled pack tag: hold the second one
		s.Pending = append(s.Pending, packTag(p))
		return
	}
	s.PackBack = s.Phase
	s.Phase = PhPack
	s.Pack = p
	s.PackPicks = p.picks()
	s.PackItems = nil
	for i := 0; i < p.shown(); i++ {
		var it Item
		switch p.Kind {
		case PkArcana:
			switch {
			case g.rng.P(0.003):
				it = Item{Kind: ItCons, Cons: XSoul}
			case s.Vouchers[VOmenGlobe] && g.rng.P(0.2):
				it = Item{Kind: ItCons, Cons: g.rollCons(XFamiliar, XCryptid)}
			default:
				it = Item{Kind: ItCons, Cons: g.rollCons(TFool, TWorld)}
			}
		case PkCelestial:
			if g.rng.P(0.003) {
				it = Item{Kind: ItCons, Cons: XBlackHole}
			} else if i == 0 && s.Vouchers[VTelescope] {
				it = Item{Kind: ItCons, Cons: handPlanet[s.mostPlayed()]}
			} else {
				it = Item{Kind: ItCons, Cons: g.rollCons(PMercury, PEris)}
			}
		case PkSpectral:
			switch {
			case g.rng.P(0.003):
				it = Item{Kind: ItCons, Cons: XSoul}
			case g.rng.P(0.003):
				it = Item{Kind: ItCons, Cons: XBlackHole}
			default:
				it = Item{Kind: ItCons, Cons: g.rollCons(XFamiliar, XCryptid)}
			}
		case PkStandard:
			it = Item{Kind: ItCard, Card: g.rollCard(0.4, 0.2, 2)}
		case PkBuffoon:
			it = Item{Kind: ItJoker, Joker: g.makeJoker(0, true)}
		}
		s.PackItems = append(s.PackItems, it)
	}
	if p.Kind == PkArcana || p.Kind == PkSpectral {
		g.drawUp(true)
	}
	for _, k := range g.effKinds() {
		if k == JHallucination && g.rng.P(s.oopsP(2)) {
			g.addTarot()
		}
	}
	t := ""
	for _, it := range s.PackItems {
		t += "[" + it.String() + "] "
	}
	g.log("    open %s: %s", p, t)
}

func packTag(p Pack) Tag {
	return [5]Tag{TagCharm, TagMeteor, TagStandard, TagBuffoon, TagEthereal}[p.Kind]
}

func (s *State) mostPlayed() HandType {
	b := HighCard
	for t := HandType(0); t < NumHands; t++ {
		if s.Hands[t].Played >= s.Hands[b].Played && s.Hands[t].Played > 0 {
			b = t
		}
	}
	return b
}

func (g *Sim) closePack() {
	s := &g.State
	s.PackItems = nil
	s.Draw = append(s.Draw, s.Hand...)
	s.Hand = nil
	s.Phase = s.PackBack
	for _, t := range []Tag{TagStandard, TagCharm, TagMeteor, TagBuffoon, TagEthereal} {
		if g.takeTag(t) {
			sz := uint8(2)
			if t == TagEthereal {
				sz = 0
			}
			for k := PkArcana; k <= PkSpectral; k++ {
				if packTag(Pack{Kind: k}) == t {
					g.openPack(Pack{Kind: k, Size: sz})
				}
			}
			return
		}
	}
}

func (g *Sim) pick(i int, targets []int) error {
	s := &g.State
	if i < 0 || i >= len(s.PackItems) {
		return fmt.Errorf("bad pick")
	}
	it := s.PackItems[i]
	switch it.Kind {
	case ItJoker:
		if s.usedJ() >= s.Slots && it.Joker.Ed != EdNeg {
			return fmt.Errorf("no joker slot")
		}
		s.Jokers = append(s.Jokers, it.Joker)
		s.syncTargets()
	case ItCard:
		g.addToDraw(it.Card)
		g.cardAdded(1)
	case ItCons:
		if err := g.useCons(it.Cons, targets); err != nil {
			return err
		}
	}
	s.PackItems = append(s.PackItems[:i:i], s.PackItems[i+1:]...)
	s.PackPicks--
	if s.PackPicks <= 0 || len(s.PackItems) == 0 {
		g.closePack()
	}
	return nil
}

// ---------------------------------------------------------------- consumables

// CanUse reports whether a consumable can be used now with these hand cards.
func (s *State) CanUse(k CKind, targets []int) bool {
	if t, ok := cTargets[k]; ok {
		if len(targets) < t[0] || len(targets) > t[1] || len(s.Hand) == 0 {
			return false
		}
	} else if needsHand(k) && len(s.Hand) < 2 {
		return false
	}
	switch k {
	case TFool:
		return s.LastTP != CNone && s.LastTP != TFool
	case TJudgement, XSoul, XWraith:
		return s.usedJ() < s.Slots
	case XAnkh:
		return len(s.Jokers) > 0
	case XHex, XEctoplasm, TWheel:
		for i := range s.Jokers {
			if s.Jokers[i].Ed == EdNone {
				return true
			}
		}
		return false
	case XAura:
		return s.Hand[targets[0]].Ed == EdNone
	}
	return true
}

func (g *Sim) useCons(k CKind, targets []int) error {
	s := &g.State
	for _, t := range targets {
		if t < 0 || t >= len(s.Hand) {
			return fmt.Errorf("bad target")
		}
	}
	if !s.CanUse(k, targets) {
		return fmt.Errorf("cannot use %s with %v", cKeys[k], targets)
	}
	enh := func(e Enh) {
		for _, t := range targets {
			s.Hand[t].Enh = e
		}
	}
	suit := func(x Suit) {
		for _, t := range targets {
			s.Hand[t].Suit = x
		}
	}
	addRandom := func(n int, ranks []uint8) {
		for i := 0; i < n; i++ {
			c := Card{Rank: ranks[g.rng.N(len(ranks))], Suit: Suit(g.rng.N(4)), Enh: Enh(1 + g.rng.N(8)), ID: g.id()}
			for c.Enh == EStone {
				c.Enh = Enh(1 + g.rng.N(8))
			}
			s.Hand = append(s.Hand, c)
		}
		g.cardAdded(n)
	}
	destroy := func(idx []int) {
		var gone, keep []Card
		for i, c := range s.Hand {
			hit := false
			for _, t := range idx {
				hit = hit || t == i
			}
			if hit {
				gone = append(gone, c)
			} else {
				keep = append(keep, c)
			}
		}
		s.Hand = keep
		g.cardsDestroyed(gone, false)
	}
	if isTarot(k) {
		s.Tarots++
	}
	last := s.LastTP
	if isTarot(k) || isPlanet(k) {
		s.LastTP = k
	}
	switch {
	case isPlanet(k):
		s.Hands[planetHand[k]].Level++
		s.PlanetSeen |= 1 << (k - PMercury)
		for i := range s.Jokers {
			if s.Jokers[i].Kind == JConstellation && !s.Jokers[i].Debuff {
				s.Jokers[i].N += 0.1
			}
		}
	}
	switch k {
	case TFool:
		g.addConsForce(last)
	case TMagician:
		enh(ELucky)
	case TEmpress:
		enh(EMult)
	case THierophant:
		enh(EBonus)
	case TLovers:
		enh(EWild)
	case TChariot:
		enh(ESteel)
	case TJustice:
		enh(EGlass)
	case TDevil:
		enh(EGold)
	case TTower:
		enh(EStone)
	case THighPriestess:
		for i := 0; i < 2; i++ {
			if s.usedC() < s.CSlots {
				g.addCons(g.rollCons(PMercury, PEris))
			}
		}
	case TEmperor:
		g.addTarot()
		g.addTarot()
	case THermit:
		add := s.Money
		if add > 20 {
			add = 20
		}
		if add > 0 {
			s.Money += add
		}
	case TWheel:
		if g.rng.P(s.oopsP(4)) {
			var c []int
			for i := range s.Jokers {
				if s.Jokers[i].Ed == EdNone {
					c = append(c, i)
				}
			}
			f := g.rng.F()
			ed := EdFoil
			if f > 0.85 {
				ed = EdPoly
			} else if f > 0.5 {
				ed = EdHolo
			}
			s.Jokers[c[g.rng.N(len(c))]].Ed = ed
		}
	case TStrength:
		for _, t := range targets {
			c := &s.Hand[t]
			if c.Rank == 14 {
				c.Rank = 2
			} else {
				c.Rank++
			}
		}
	case THangedMan:
		destroy(targets)
	case TDeath:
		a, b := targets[0], targets[1]
		if a > b {
			a, b = b, a
		}
		id := s.Hand[a].ID
		s.Hand[a] = s.Hand[b]
		s.Hand[a].ID = id
	case TTemperance:
		v := 0
		for i := range s.Jokers {
			v += s.Jokers[i].SellValue()
		}
		if v > 50 {
			v = 50
		}
		s.Money += v
	case TStar:
		suit(Diamonds)
	case TMoon:
		suit(Clubs)
	case TSun:
		suit(Hearts)
	case TWorld:
		suit(Spades)
	case TJudgement:
		g.spawnJoker(0)
	case XFamiliar:
		destroy([]int{g.rng.N(len(s.Hand))})
		addRandom(3, []uint8{11, 12, 13})
	case XGrim:
		destroy([]int{g.rng.N(len(s.Hand))})
		addRandom(2, []uint8{14})
	case XIncantation:
		destroy([]int{g.rng.N(len(s.Hand))})
		addRandom(4, []uint8{2, 3, 4, 5, 6, 7, 8, 9, 10})
	case XTalisman:
		s.Hand[targets[0]].Seal = SGold
	case XDejaVu:
		s.Hand[targets[0]].Seal = SRed
	case XTrance:
		s.Hand[targets[0]].Seal = SBlue
	case XMedium:
		s.Hand[targets[0]].Seal = SPurple
	case XAura:
		f := g.rng.F()
		ed := EdFoil
		if f > 0.85 {
			ed = EdPoly
		} else if f > 0.5 {
			ed = EdHolo
		}
		s.Hand[targets[0]].Ed = ed
	case XWraith:
		g.spawnJoker(3)
		s.Money = 0
	case XSigil:
		x := Suit(g.rng.N(4))
		for i := range s.Hand {
			s.Hand[i].Suit = x
		}
	case XOuija:
		r := uint8(2 + g.rng.N(13))
		for i := range s.Hand {
			s.Hand[i].Rank = r
		}
		s.HandSize--
	case XEctoplasm:
		var c []int
		for i := range s.Jokers {
			if s.Jokers[i].Ed == EdNone {
				c = append(c, i)
			}
		}
		s.Jokers[c[g.rng.N(len(c))]].Ed = EdNeg
		s.HandSize--
	case XImmolate:
		var idx []int
		for n := 0; n < 5 && n < len(s.Hand); {
			i := g.rng.N(len(s.Hand))
			dup := false
			for _, t := range idx {
				dup = dup || t == i
			}
			if !dup {
				idx = append(idx, i)
				n++
			}
		}
		destroy(idx)
		s.Money += 20
	case XAnkh:
		j := s.Jokers[g.rng.N(len(s.Jokers))]
		var keep []Joker
		for _, o := range s.Jokers {
			if o.Eternal || o.ID == j.ID {
				keep = append(keep, o)
			}
		}
		s.Jokers = keep
		if j.Ed == EdNeg {
			j.Ed = EdNone
		}
		j.ID = g.id()
		if s.usedJ() < s.Slots {
			s.Jokers = append(s.Jokers, j)
		}
	case XHex:
		var c []int
		for i := range s.Jokers {
			if s.Jokers[i].Ed == EdNone {
				c = append(c, i)
			}
		}
		at := c[g.rng.N(len(c))]
		s.Jokers[at].Ed = EdPoly
		id := s.Jokers[at].ID
		var keep []Joker
		for _, o := range s.Jokers {
			if o.Eternal || o.ID == id {
				keep = append(keep, o)
			}
		}
		s.Jokers = keep
	case XCryptid:
		for i := 0; i < 2; i++ {
			c := s.Hand[targets[0]]
			c.ID = g.id()
			s.Hand = append(s.Hand, c)
		}
		g.cardAdded(2)
	case XSoul:
		g.spawnJoker(4)
	case XBlackHole:
		for i := range s.Hands {
			s.Hands[i].Level++
		}
	}
	if s.Phase == PhHand {
		g.setDebuffs()
	}
	s.syncTargets()
	return nil
}

func (g *Sim) addConsForce(k CKind) {
	if k != CNone {
		g.addCons(k)
	}
}

func (g *Sim) redeem(v Voucher) {
	s := &g.State
	s.Vouchers[v] = true
	switch v {
	case VCrystalBall:
		s.CSlots++
	case VGrabber, VNachoTong:
		s.HandsMax++
	case VWasteful, VRecyclomancy:
		s.DiscMax++
	case VAntimatter:
		s.Slots++
	case VPaintBrush, VPalette:
		s.HandSize++
	case VHieroglyph:
		s.Ante--
		s.HandsMax--
	case VPetroglyph:
		s.Ante--
		s.DiscMax--
	case VRerollSurplus, VRerollGlut:
		s.RerollCost -= 2
		if s.RerollCost < 0 {
			s.RerollCost = 0
		}
	case VOverstock, VOverstockPlus:
		g.fillShop()
	case VClearance, VLiquidation:
		for i := range s.Shop {
			it := &s.Shop[i]
			if it.Cost == 0 {
				continue
			}
			switch it.Kind {
			case ItJoker:
				if !it.Joker.Rental {
					it.Joker.Cost = s.price(jokerTable[it.Joker.Kind].Cost, it.Joker.Ed)
					it.Cost = it.Joker.Cost
				}
			case ItCons:
				it.Cost = s.price(consBase(it.Cons), EdNone)
			case ItCard:
				it.Cost = s.price(1, it.Card.Ed)
			}
		}
		for i := range s.Packs {
			if s.Packs[i].Cost > 0 {
				s.Packs[i].Cost = s.price(4+2*int(s.Packs[i].Size), EdNone)
			}
		}
	}
}

func (g *Sim) onSell() {
	for i := range g.Jokers {
		if g.Jokers[i].Kind == JCampfire && !g.Jokers[i].Debuff {
			g.Jokers[i].N += 0.25
		}
	}
}

func (s *State) debtFloor() int {
	return -20 * s.countJ(JCreditCard)
}

// Do applies one action, or returns an error and changes nothing important.
func (g *Sim) Do(a Action) error {
	s := &g.State
	g.Stats.Actions++
	pay := func(c int) error {
		if s.Money-c < s.debtFloor() && c > 0 {
			return fmt.Errorf("cannot afford $%d with $%d", c, s.Money)
		}
		s.Money -= c
		return nil
	}
	switch a.Kind {
	case AOrder:
		if len(a.Cards) != len(s.Jokers) || s.JHidden {
			return fmt.Errorf("bad joker order")
		}
		n := make([]Joker, len(s.Jokers))
		seen := make([]bool, len(s.Jokers))
		for i, k := range a.Cards {
			if k < 0 || k >= len(n) || seen[k] {
				return fmt.Errorf("bad joker order")
			}
			seen[k] = true
			n[i] = s.Jokers[k]
		}
		s.Jokers = n
		return nil
	case AUse:
		if a.Idx < 0 || a.Idx >= len(s.Cons) {
			return fmt.Errorf("bad consumable")
		}
		c := s.Cons[a.Idx]
		if !s.CanUse(c.Kind, a.Cards) {
			return fmt.Errorf("cannot use %s %v", cKeys[c.Kind], a.Cards)
		}
		s.Cons = append(s.Cons[:a.Idx:a.Idx], s.Cons[a.Idx+1:]...)
		g.log("    use %s on %v", cKeys[c.Kind], g.cardsAt(a.Cards))
		return g.useCons(c.Kind, a.Cards)
	case ASellCons:
		if a.Idx < 0 || a.Idx >= len(s.Cons) {
			return fmt.Errorf("bad consumable")
		}
		c := s.Cons[a.Idx]
		v := c.Cost / 2
		if v < 1 {
			v = 1
		}
		s.Money += v + c.Extra
		s.Cons = append(s.Cons[:a.Idx:a.Idx], s.Cons[a.Idx+1:]...)
		g.onSell()
		return nil
	case ASellJoker:
		if a.Idx < 0 || a.Idx >= len(s.Jokers) || s.Jokers[a.Idx].Eternal {
			return fmt.Errorf("cannot sell joker %d", a.Idx)
		}
		j := s.Jokers[a.Idx]
		s.Money += j.SellValue()
		g.removeJoker(a.Idx)
		g.log("    sell %s", j.Name())
		g.onSell()
		if !j.Debuff {
			switch j.Kind {
			case JLuchador:
				if s.Phase == PhHand && s.Blind == 2 {
					s.BossOff = true
				}
			case JDietCola:
				s.Pending = append(s.Pending, TagDouble)
			case JInvisible:
				if j.N >= 2 && len(s.Jokers) > 0 && s.usedJ() < s.Slots {
					c := s.Jokers[g.rng.N(len(s.Jokers))]
					c.ID = g.id()
					if c.Ed == EdNeg {
						c.Ed = EdNone
					}
					if c.Kind == JInvisible {
						c.N = 0
					}
					s.Jokers = append(s.Jokers, c)
				}
			}
		}
		if s.Phase == PhHand && s.boss() == BVerdant {
			s.BossOff = true
		}
		if s.Phase == PhHand {
			g.setDebuffs()
		}
		return nil
	}
	switch s.Phase {
	case PhBlind:
		switch a.Kind {
		case ASelect:
			g.startRound()
			return nil
		case ASkipBlind:
			if s.Blind == 2 {
				return fmt.Errorf("boss cannot be skipped")
			}
			t := s.Tags[s.Blind]
			s.Blind++
			s.Skips++
			g.log("ante %d: skip for %s", s.Ante, tagNames[t])
			g.gainTag(t)
			return nil
		case ABossReroll:
			ok := s.Vouchers[VRetcon] || (s.Vouchers[VDirectorsCut] && s.BossRolls == 0)
			if !ok {
				return fmt.Errorf("no boss reroll")
			}
			if err := pay(10); err != nil {
				return err
			}
			s.BossRolls++
			s.Boss = g.rollBoss()
			return nil
		}
	case PhHand:
		switch a.Kind {
		case APlay:
			return g.play(a.Cards)
		case ADiscard:
			return g.discard(a.Cards)
		}
	case PhCash:
		if a.Kind == ACashOut {
			g.openShop()
			return nil
		}
	case PhPack:
		switch a.Kind {
		case APick:
			if a.Idx >= 0 && a.Idx < len(s.PackItems) {
				g.log("      pick %s on %v", s.PackItems[a.Idx].String(), g.cardsAt(a.Cards))
			}
			return g.pick(a.Idx, a.Cards)
		case ASkipPack:
			for i := range s.Jokers {
				if s.Jokers[i].Kind == JRedCard && !s.Jokers[i].Debuff {
					s.Jokers[i].N += 3
				}
			}
			g.closePack()
			return nil
		}
	case PhShop:
		switch a.Kind {
		case ABuy:
			if a.Idx < 0 || a.Idx >= len(s.Shop) {
				return fmt.Errorf("bad shop index")
			}
			it := s.Shop[a.Idx]
			if it.Kind == ItJoker && s.usedJ() >= s.Slots && it.Joker.Ed != EdNeg {
				return fmt.Errorf("no joker slot")
			}
			if it.Kind == ItCons && s.usedC() >= s.CSlots {
				return fmt.Errorf("no consumable slot")
			}
			if err := pay(it.Cost); err != nil {
				return err
			}
			g.log("    buy %s for $%d", it.String(), it.Cost)
			s.Shop = append(s.Shop[:a.Idx:a.Idx], s.Shop[a.Idx+1:]...)
			switch it.Kind {
			case ItJoker:
				s.Jokers = append(s.Jokers, it.Joker)
				s.syncTargets()
			case ItCons:
				s.Cons = append(s.Cons, Consumable{Kind: it.Cons, ID: g.id(), Cost: s.price(consBase(it.Cons), EdNone)})
			case ItCard:
				g.addToDraw(it.Card)
				g.cardAdded(1)
			}
			return nil
		case ABuyVoucher:
			if a.Idx < 0 || a.Idx >= len(s.ShopV) {
				return fmt.Errorf("bad voucher")
			}
			if err := pay(s.price(10, EdNone)); err != nil {
				return err
			}
			v := s.ShopV[a.Idx]
			g.log("    voucher %s", vKeys[v])
			s.ShopV = append(s.ShopV[:a.Idx:a.Idx], s.ShopV[a.Idx+1:]...)
			g.redeem(v)
			return nil
		case ABuyPack:
			if a.Idx < 0 || a.Idx >= len(s.Packs) || s.Packs[a.Idx].Sold {
				return fmt.Errorf("bad pack")
			}
			if err := pay(s.Packs[a.Idx].Cost); err != nil {
				return err
			}
			s.Packs[a.Idx].Sold = true
			g.openPack(s.Packs[a.Idx])
			return nil
		case AReroll:
			if s.FreeRolls > 0 {
				s.FreeRolls--
			} else {
				if err := pay(s.RerollCost); err != nil {
					return err
				}
				s.RerollCost++
			}
			s.Rerolls++
			for i := range s.Jokers {
				if s.Jokers[i].Kind == JFlash && !s.Jokers[i].Debuff {
					s.Jokers[i].N += 2
				}
			}
			s.Shop = s.Shop[:0]
			g.fillShop()
			g.editionTags()
			g.log("    reroll: $%d  %s", s.Money, g.shopText())
			return nil
		case ANextRound:
			for _, k := range g.effKinds() {
				if k == JPerkeo && len(s.Cons) > 0 {
					c := s.Cons[g.rng.N(len(s.Cons))]
					c.Neg = true
					c.ID = g.id()
					s.Cons = append(s.Cons, c)
				}
			}
			s.Phase = PhBlind
			return nil
		}
	}
	return fmt.Errorf("action %q not allowed now (phase %d)", actNames[a.Kind], s.Phase)
}

func (g *Sim) cardsAt(idx []int) (cs []Card) {
	for _, i := range idx {
		if i >= 0 && i < len(g.Hand) {
			cs = append(cs, g.Hand[i])
		}
	}
	return
}

// Run plays a whole game and returns the finished simulator.
func Run(b Bot, seed uint64, deck Deck, stake int, log func(string)) *Sim {
	g := NewSim(seed, deck, stake)
	g.Log = log
	fails := 0
	for g.Phase != PhOver && g.Stats.Actions < 20000 {
		var a Action
		if g.Phase == PhCash {
			a = Action{Kind: ACashOut}
		} else {
			a = b.Act(&g.State)
		}
		if err := g.Do(a); err != nil {
			fails++
			g.log("!! %s: %v", actNames[a.Kind], err)
			if fails > 50 {
				panic(fmt.Sprintf("bot %s stuck: %s: %v", b.Name(), actNames[a.Kind], err))
			}
		}
	}
	return g
}
