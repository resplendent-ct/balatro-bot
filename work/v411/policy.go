package main

import (
	"fmt"
	"math"
)

// Compare a potential purchase to keeping this exact lineup.
// All candidates in one shop use common random numbers.
type market struct {
	*shopEval
	p                          *Params
	normal, boss, safe, stress float64
	late, rounds, reserve      float64
	wealth                     float64
}

func bound(x, lo, hi float64) float64 { return math.Min(hi, math.Max(lo, x)) }
func unit(x float64) float64          { return bound(x, 0, 1) }

func (b *SearchBot) startMarket(s *State) *market {
	x := b.shopContext(s)
	p := &b.P
	m := &market{shopEval: x, p: p}
	m.rounds = float64(3*(8-s.Ante) + 2 - s.Blind)
	if s.Ante > 8 {
		m.rounds = 4 - float64(s.Blind)
	}
	m.late = unit(1 - m.rounds/8)
	c := x.v.core(s, x.h, p.Deals)
	x.bd = c.now
	m.normal = c.now.mean - math.Log(s.needFor(s.Ante, s.Blind, BNone))
	m.boss = meanLog(c.atBoss) - math.Log(s.needFor(s.Ante, 2, s.Boss)) - c.bossCut
	m.safe = math.Min(m.normal, m.boss+float64(2-s.Blind)*0.46)
	if s.Blind == 2 {
		m.safe = m.boss
	}
	if c.check.n > 0 {
		m.safe = math.Min(m.safe, .3*m.safe+.7*c.check.margin)
	}
	m.stress = unit((0.56*p.Cushion - m.safe) * 1.6)
	m.reserve = math.Min(5*float64(s.interestCap()), 25+float64(max(0, s.Ante-3))*3)
	if s.Deck == DGreen {
		m.reserve = 8
	}
	m.reserve *= unit(m.rounds/4) * p.Keep * (1 - .88*m.stress)
	m.wealth = m.cashValue(s.Money)
	return m
}
func meanLog(v []float64) float64 {
	r := 0.
	for _, x := range v {
		r += x
	}
	return r / math.Max(1, float64(len(v)))
}

func (m *market) cashValue(c int) float64 {
	a := float64(c)
	cap := m.reserve
	above := math.Max(0, a-cap)
	// Dollars under the interest cap have value over several future shops.
	parked := math.Min(cap, math.Max(a, 0))
	interest := math.Floor(parked / 5)
	if m.s.Deck == DGreen {
		interest = 0
	}
	return m.p.Bank * (unit(m.rounds/5)*(.032*parked+.046*interest+.055*math.Min(a, 0)) +
		unit(m.rounds/2)*(.015*math.Min(above, 14)+.006*math.Max(0, above-14)) + .00035*a)
}
func (m *market) price(n int) float64 {
	return m.wealth - m.cashValue(m.s.Money-n) + m.spendScore(n)
}

func (m *market) quality(t *State, c *core) float64 {
	n := math.Log(t.needFor(t.Ante, t.Blind, BNone))
	d := math.Log(t.needFor(t.Ante, 2, t.Boss)) + c.bossCut
	ordinary := c.now.mean
	boss := meanLog(c.atBoss)
	margin := ordinary - n
	if t.Blind == 2 {
		margin = boss - d
	}
	// Survival now, plus a shorter forecast of the same engine with its counters grown.
	horizon := math.Min(m.rounds, 9*m.p.Horizon)
	late := m.late
	long := ordinary + horizon*c.slope
	bossMargin := boss - d + .46*float64(2-t.Blind)
	urgency := 1.0 - 0.8*late
	sat := func(f float64) float64 { return math.Min(f, 0.45) + .12*bound(f-0.45, 0, 1) }
	score := m.p.Early * (.60*sat(margin) + .32*sat(bossMargin))
	score += .16*ordinary + .12*boss
	score += urgency * m.p.Growth * .42 * long
	income := math.Min(6, c.income) + .20*math.Max(c.income-6, 0)
	score += m.p.Income * .034 * math.Min(m.rounds, 5) * income * (1 - .75*m.stress)
	score -= m.p.Rent * .025 * math.Min(m.rounds, 5) * (c.rent + .60*c.lease)
	score += math.Min(m.rounds, 6) * c.grow * .49 * (1 - .6*m.stress)
	if m.p.Guard > 0 {
		xs := c.now.lnT
		if t.Blind == 2 {
			xs = c.atBoss
		}
		failure := 0.
		for _, x := range xs {
			th := n
			if t.Blind == 2 {
				th = d
			}
			failure += logistic((th + .05 - x) * 6.0)
		}
		score -= m.p.Guard * (.46 + late) * failure / float64(len(xs))
	}
	if c.check.n > 0 {
		score += m.p.Forward * (.22*sat(c.check.margin) - (.29+.56*late)*c.check.failure)
	}
	score += m.p.Stick * m.stickerValue(t)
	if t.Deck == DPlasma && m.p.PlasmaPlan > 0 {
		generic := m.p.Foil*m.synergy(t) + m.p.Team*m.potential(t, c) + m.p.Tempo*m.prospects(t, c)
		score += m.plasmaPlan(t, generic) + m.rescueValue(t, c) + m.p.RentLimit*m.commitment(t)
	} else {
		score += m.p.Foil*m.synergy(t) + m.p.RentLimit*m.commitment(t)
		score += m.p.Team * m.potential(t, c)
		score += m.p.Tempo*m.prospects(t, c) + m.rescueValue(t, c)
	}
	return score
}
func (m *market) stickerValue(t *State) float64 {
	val := 0.
	for i := range t.Jokers {
		j := &t.Jokers[i]
		if j.Rental {
			val -= .015 * math.Min(3, m.rounds) * m.p.Rent
		}
		if j.Eternal && j.Ed != EdNeg {
			val -= .18 * unit(m.rounds/5)
			if j.Rental {
				val -= .18 * unit(m.rounds/6)
			}
		} else if !j.Eternal {
			val += .012 * float64(min(6, j.SellValue())) * unit(m.rounds/3)
		}
		if j.Perish > 0 && m.rounds >= float64(j.Perish) {
			val -= .045
		}
		if j.Ed == EdNeg && !j.Rental && !j.Debuff {
			val += .05
		}
	}
	return val
}
func (m *market) potential(t *State, c *core) float64 {
	val := 0.
	for i := range t.Jokers {
		j := &t.Jokers[i]
		if j.Debuff {
			continue
		}
		v := 0.
		switch j.Kind {
		case JBlueprint, JBrainstorm:
			v = .27
		case JPhotograph:
			v = .12
		case JHangingChad:
			v = .20
		case JMrBones:
			v = .31
		case JInvisible:
			v = .16
		case JBurnt:
			v = .32
		case JTrading:
			v = .13
		case JWee, JGreenJoker, JTrousers, JRunner, JCastle, JSquare, JFlash, JSupernova:
			v = .08
		case JHologram, JConstellation:
			v = .22
		case JRiffRaff:
			if t.usedJ() < t.Slots-1 {
				v = .27
			}
		case JCardSharp, JBlackboard:
			v = .14
		case JMadness:
			v = .45
			for k := range t.Jokers {
				if k != i && !t.Jokers[k].Eternal {
					v -= .18
				}
			}
		case JMail:
			v = .025
		case JRocket, JGolden, JCloud9:
			v = -.01
		case JToTheMoon:
			if t.Money < 12 {
				v = -.14
			}
		case JFortuneTeller, JThrowback:
			v = .13
		case JLoyaltyCard:
			if j.N == 0 && m.rounds > 1 {
				v = -.26
			}
		}
		v += m.p.Xmult * longBonus(t, j)
		if j.Perish > 0 {
			v *= .25
		}
		val += v
	}
	return val * unit(m.rounds/7)
}
func (m *market) delta(f func(*State)) float64 {
	t := *m.s
	t.Jokers = append([]Joker(nil), m.s.Jokers...)
	f(&t)
	c := m.v.core(&t, m.h, m.p.Deals)
	return m.quality(&t, c) - m.base + m.cashValue(t.Money) - m.wealth
}

// value of going up a planet level
func (m *market) planet(k CKind, cost int) float64 {
	h := planetHand[k]
	g := m.delta(func(t *State) {
		t.Hands[h].Level++
		t.Money -= cost
		for i := range t.Jokers {
			if t.Jokers[i].Kind == JConstellation && !t.Jokers[i].Debuff {
				t.Jokers[i].N += .1
			}
		}
	})
	if h == engineHand(m.s) {
		g += .07 * m.p.Levels
	}
	return g
}
func (m *market) joker(j Joker, cost int) (float64, int) {
	s := m.s
	g, at := -1e9, -1
	test := func(k int) {
		sv := 0
		if k >= 0 {
			sv = s.Jokers[k].SellValue()
		}
		if cost > 0 && cost > s.Money+sv-afterSaleFloor(s, k) {
			return
		}
		val := m.delta(func(t *State) {
			t.Money += sv - cost
			if k == -1 {
				t.Jokers = append(t.Jokers, j)
			} else {
				t.Jokers = append(t.Jokers[:k:k], t.Jokers[k+1:]...)
				growCampfire(t)
				t.Jokers = append(t.Jokers, j)
			}
			t.syncTargets()
		})
		if k < 0 && cost > 0 && j.Eternal == false && j.SellValue() > cost {
			val = math.Max(val, -m.price(cost-j.SellValue()))
		}
		if val > g {
			g, at = val, k
		}
	}
	if s.usedJ() < s.Slots || j.Ed == EdNeg {
		test(-1)
	}
	if s.usedJ() >= s.Slots && j.Ed != EdNeg || (cost > 0 && cost > s.Money-s.debtFloor()) {
		for i := range s.Jokers {
			if o := &s.Jokers[i]; !o.Eternal && o.Ed != EdNeg && !(o.Kind == JInvisible && o.N >= 2 && len(s.Jokers) > 1) {
				test(i)
			}
		}
	}
	return g, at
}
func (m *market) sell(i int) float64 {
	return m.delta(func(t *State) {
		t.Money += t.Jokers[i].SellValue()
		t.Jokers = append(t.Jokers[:i:i], t.Jokers[i+1:]...)
		growCampfire(t)
	})
}
func (m *market) setBase() { m.base = m.quality(m.s, m.v.core(m.s, m.h, m.p.Deals)) }
func (b *SearchBot) market(s *State) Action {
	if s.Phase == PhShop {
		for i, con := range s.Cons {
			if s.fuel(con.Kind) {
				return Action{Kind: ASellCons, Idx: i, Why: "raise Campfire before the boss"}
			}
			if !needsHand(con.Kind) && b.wantUse(s, con.Kind) && s.CanUse(con.Kind, nil) {
				return Action{Kind: AUse, Idx: i}
			}
		}
	}
	m := b.startMarket(s)
	m.setBase()
	if s.Phase == PhPack {
		return m.packChoice()
	}
	best := Action{Kind: ANextRound}
	top := m.p.MinGain
	sell := -1
	consider := func(g float64, a Action, i int) {
		b.say("      %-30s  %+.3f", a.Why, g)
		if g > top {
			top, best, sell = g, a, i
		}
	}
	for i, it := range s.Shop {
		if it.Kind == ItJoker {
			g, k := m.joker(it.Joker, it.Cost)
			consider(g, Action{Kind: ABuy, Idx: i, Why: "buy " + it.Joker.Name()}, k)
		} else if it.Cost <= s.Money-s.debtFloor() {
			if it.Kind == ItCons && s.usedC() < s.CSlots {
				g := m.cons(it.Cons, it.Cost)
				if s.fuel(it.Cons) {
					g = m.campfireDeal(it.Cons, it.Cost)
				}
				consider(g, Action{Kind: ABuy, Idx: i, Why: "buy " + cKeys[it.Cons]}, -1)
			} else if it.Kind == ItCard {
				g := m.single(it.Card) - m.price(it.Cost)
				consider(g, Action{Kind: ABuy, Idx: i, Why: "buy " + it.Card.String()}, -1)
			}
		}
	}
	for i, p := range s.Packs {
		if !p.Sold && p.Cost <= s.Money-s.debtFloor() {
			consider(m.pack(p), Action{Kind: ABuyPack, Idx: i, Why: p.String()}, -1)
		}
	}
	for i, v := range s.ShopV {
		if s.price(10, EdNone) <= s.Money-s.debtFloor() {
			consider(m.voucher(v), Action{Kind: ABuyVoucher, Idx: i, Why: vKeys[v]}, -1)
		}
	}
	rc := s.RerollCost
	if s.FreeRolls > 0 {
		rc = 0
	}
	if s.Rerolls < 20 && s.Money >= rc {
		consider(m.reroll(rc), Action{Kind: AReroll, Why: fmt.Sprintf("reroll $%d", rc)}, -1)
	}
	if sell < 0 && (best.Kind == ANextRound || best.Kind == AReroll) {
		if i, upgrade := m.bridgeUpgrade(top); i >= 0 {
			b.queue = append(b.queue, upgrade)
			return Action{Kind: ASellJoker, Idx: i, Why: "fund a visible upgrade"}
		}
	}
	if sell >= 0 {
		b.queue = append(b.queue, best)
		return Action{Kind: ASellJoker, Idx: sell, Why: "make room"}
	}
	if best.Kind == ANextRound {
		if m.p.Trade > 0 {
			if i := m.sellConsumable(); i >= 0 {
				return Action{Kind: ASellCons, Idx: i, Why: "free a consumable slot"}
			}
		}
		at, hi := -1, .032
		for i, j := range s.Jokers {
			if j.Eternal {
				continue
			}
			if !(m.p.Trade > 0 && s.Money < 25 && (s.Money+j.SellValue())/5 > s.Money/5) && !j.Rental && !j.Debuff && j.Kind != JInvisible && j.Kind != JDietCola && j.Kind != JEgg && j.Kind != JGift {
				continue
			}
			v := m.sell(i)
			if j.Kind == JInvisible && j.N >= 2 && len(s.Jokers) > 1 {
				v += .6
			}
			if j.Kind == JDietCola {
				v += .1
			}
			if v > hi {
				at, hi = i, v
			}
		}
		if at >= 0 {
			return Action{Kind: ASellJoker, Idx: at, Why: "trade for cash"}
		}
		if a, ok := b.arrange(s, true); ok {
			return a
		}
	}
	return best
}

func (m *market) cons(k CKind, cost int) float64 {
	s := m.s
	if isPlanet(k) {
		return m.planet(k, cost)
	}
	g, cash := m.consGrowth(k)
	switch k {
	case THermit:
		cash = math.Min(20, math.Max(0, float64(s.Money-cost)))
		if cost > 0 && s.Money < 18 {
			cash = math.Max(cash, 9)
		}
	case TTemperance:
		if cash == 0 {
			return -1
		}
	case TFool:
		if s.LastTP == TFool || s.LastTP == CNone {
			return -1
		}
		if isPlanet(s.LastTP) {
			return m.planet(s.LastTP, cost)
		}
		if s.LastTP == THermit || s.LastTP == TTemperance || s.LastTP == TEmperor {
			return m.cons(s.LastTP, cost)
		}
	case TJudgement:
		if s.usedJ() >= s.Slots {
			return -1
		}
		g = .24
	case THighPriestess:
		g = .11
	case TEmperor:
		g = .15
	case TWheel:
		if !s.CanUse(k, nil) {
			return -1
		}
		g = .068
	case TChariot:
		g = .065
	case TJustice:
		g = .11
	case TDeath:
		g = .075
	case THangedMan:
		g = .045
	case TDevil:
		cash = 4
	case TStar, TWorld, TMoon, TSun:
		suit := map[CKind]Suit{TStar: Diamonds, TWorld: Spades, TMoon: Clubs, TSun: Hearts}[k]
		if s.Deck == DCheckered && suit != s.mainSuit() {
			g = .001
		}
	case XTrance:
		g = .34
	case XMedium:
		g = .19
	case XDejaVu:
		g = .13
	case XBlackHole:
		g = .65
	case XWraith:
		if s.Money > 7 {
			return -1
		}
	}
	if m.p.Gold > 0 {
		g += m.p.Gold * m.tacticalTarot(k, cost)
	}
	return m.p.Reveal*g - m.price(cost-int(cash)) + .001*cash
}
func (m *market) single(card Card) float64 {
	s := m.s
	g := -.019
	if s.hasJ(JHologram) {
		g += .25
	}
	if s.Deck == DCheckered && card.Suit >= Clubs {
		g -= .04
	}
	switch card.Seal {
	case SBlue:
		g += .43 + .23*m.p.Gold
	case SPurple:
		g += .24
	case SGold:
		g += .11
	case SRed:
		g += .055
	}
	switch card.Enh {
	case ESteel, EGlass:
		g += .08
	case EGold, ELucky:
		g += .1
	case EMult, EBonus:
		g += .034
	}
	if card.Ed != EdNone {
		g += .09
	}
	return g
}
func (m *market) pack(p Pack) float64 {
	s := m.s
	room := float64(s.Slots - s.usedJ())
	mult := []float64{1, 1.30, 1.72}[p.Size]
	risk := m.stress
	g := 0.
	switch p.Kind {
	case PkBuffoon:
		g = (.12 + .037*room + .17*risk) * m.p.PkBuf
	case PkCelestial:
		g = (.103 + .04*risk) * m.p.PkCel
		if s.Vouchers[VTelescope] {
			g += .13
		}
		if s.hasJ(JConstellation) || s.hasJ(JAstronomer) {
			g += .105
		}
		if s.Deck == DCheckered {
			g += .029
		}
	case PkArcana:
		g = (.115 + .03*m.p.Gold + .024*risk) * m.p.PkArc
		if s.Money >= 15 || s.hasJ(JEgg) {
			g += .046
		}
		if s.hasJ(JFortuneTeller) || s.hasJ(JVampire) {
			g += .052
		}
	case PkStandard:
		g = (.056 + .046*m.p.Gold*unit(m.rounds/8)) * m.p.PkStd
		if s.hasJ(JHologram) {
			g += .22
		}
	case PkSpectral:
		g = .158 * m.p.PkSpe
	}
	if s.hasJ(JRedCard) || s.hasJ(JHallucination) {
		g += .06
	}
	if s.Money-p.Cost < 4 && p.Kind != PkBuffoon && risk < .5 {
		g *= .70
	}
	return g*mult*m.p.PackScale - m.price(p.Cost)
}
func (m *market) voucher(k Voucher) float64 {
	cost := m.s.price(10, EdNone)
	value := 0.
	switch k {
	case VGrabber, VNachoTong:
		return m.delta(func(t *State) { t.HandsMax++; t.Money -= cost }) + .065
	case VWasteful, VRecyclomancy:
		return m.delta(func(t *State) { t.DiscMax++; t.Money -= cost }) + .015
	case VPaintBrush, VPalette:
		return m.delta(func(t *State) { t.HandSize++; t.Money -= cost }) + .065
	case VDirectorsCut, VRetcon:
		if m.p.Post == 0 {
			return -1
		}
		value = .19
		if k == VRetcon {
			return -1
		}
		if m.b.bossThreat(m.s) > .45 && m.boss < .4 && m.s.Money >= cost+10 {
			return .48 - m.price(cost)
		}
	case VAntimatter:
		value = .59
	case VTelescope:
		value = .40
	case VClearance, VLiquidation:
		value = .31
	case VOverstock, VOverstockPlus:
		value = .18
	case VObservatory:
		value = .22
	case VSeedMoney, VMoneyTree:
		if m.s.Money > 35 {
			value = .24
		}
	case VRerollSurplus, VRerollGlut:
		value = .14
	case VHieroglyph, VPetroglyph:
		if m.s.Blind == 0 && m.s.Ante > 2 && m.s.HandsMax > 3 && m.s.DiscMax > 1 && m.stress > .45 {
			value = .46
		}
	}
	if value <= 0 {
		return -1
	}
	return value*m.p.Voucher*unit(m.rounds/6) - m.price(cost)
}
func (m *market) reroll(rc int) float64 {
	s := m.s
	if rc == 0 {
		return .01
	}
	if s.Money-rc < 3 && !s.hasJ(JFlash) && m.stress < .9 {
		return -1
	}
	g := .090 + .115*m.stress
	if s.hasJ(JFlash) {
		g += .065
	}
	if s.usedJ() < s.Slots {
		g += .044
	}
	return g*m.p.Reroll*float64(s.shopSize())*.5 - m.price(rc)
}
func (m *market) packChoice() Action {
	s, b := m.s, m.b
	best := Action{Kind: ASkipPack}
	top := 0.
	if s.hasJ(JRedCard) && s.PackPicks <= 1 {
		top = .115
		if m.p.Charge > 0 {
			top = m.redCardBonus()
		}
	}
	sell := -1
	for i, it := range s.PackItems {
		var t []int
		g, j := -1., -1
		switch it.Kind {
		case ItJoker:
			g, j = m.joker(it.Joker, 0)
			if j < 0 && !it.Joker.Eternal && s.usedJ() < s.Slots {
				g = math.Max(g, -m.price(-it.Joker.SellValue()))
			}
		case ItCons:
			if it.Cons == XImmolate && len(s.Hand) < 7 {
				continue
			}
			if _, ok := cTargets[it.Cons]; ok {
				var valid bool
				t, valid = b.targetsFor(s, it.Cons)
				if !valid {
					continue
				}
			}
			if !s.CanUse(it.Cons, t) {
				if m.p.Charge > 0 {
					g, j = m.roomForSummon(it.Cons)
				}
				if j < 0 {
					continue
				}
			} else {
				g = m.cons(it.Cons, 0)
			}
		case ItCard:
			g = m.single(it.Card)
		}
		b.say("      pack %-28s %+.3f", it.String(), g)
		if g > top {
			top, sell, best = g, j, Action{Kind: APick, Idx: i, Cards: t}
		}
	}
	if sell >= 0 {
		b.queue = append(b.queue, best)
		return Action{Kind: ASellJoker, Idx: sell, Why: "replace from pack"}
	}
	return best
}
func (b *SearchBot) pickBlind(s *State) Action {
	if a, ok := b.arrange(s, true); ok {
		return a
	}
	if b.changeBoss(s) {
		return Action{Kind: ABossReroll, Why: "dangerous boss matchup"}
	}
	if s.Blind >= 2 || b.P.Skip == 0 {
		return Action{Kind: ASelect}
	}
	tag := s.Tags[s.Blind]
	// Price a tag against a full round of income, upgrades, and shopping.
	value := 0.
	switch tag {
	case TagInvestment:
		value = 21
	case TagEconomy:
		value = float64(min(40, s.Money))
	case TagHandy:
		value = float64(s.PlayedRun)
	case TagGarbage:
		value = float64(s.UnusedDisc)
	case TagSpeed:
		value = 5 * float64(s.Skips+1)
	case TagNegative:
		value = 10
	case TagHolo, TagFoil, TagPoly:
		value = 9
	case TagCharm:
		value = 7
	case TagMeteor:
		value = 8
		if s.Vouchers[VTelescope] || s.hasJ(JConstellation) {
			value = 15
		}
	case TagTopup:
		if s.usedJ() < s.Slots-1 {
			value = 12
		}
	case TagBuffoon:
		value = 13
	case TagRare:
		value = 8
	case TagCoupon:
		value = 12
	case TagEthereal:
		value = 9
	case TagStandard:
		value = 4
		if s.hasJ(JHologram) {
			value = 13
		}
	case TagOrbital:
		value = 6
	}
	cost := float64(s.blindReward(s.Blind, BNone)+s.roundHands()-1+min(5, s.Money/5)) + 5
	if s.Round == 0 && s.Blind == 0 {
		cost += .5
	}
	if s.Round == 0 && s.Blind == 1 && s.Stake >= 1 {
		cost += 12
	}
	if s.hasJ(JThrowback) {
		value += 6
	}
	if s.hasJ(JMadness) || s.hasJ(JRocket) || s.hasJ(JMail) || s.hasJ(JGolden) || s.hasJ(JCloud9) {
		cost += 4
	}
	if s.Ante >= 7 && tag != TagBoss {
		value *= .63
	}
	if b.P.Open > 0 {
		value, cost = b.skipValue(s, tag, value, cost)
	}
	if b.P.BlindPlan > 0 {
		value, cost = b.openingRisk(s, tag, value, cost)
	}
	if value*b.P.TagRate > cost && (b.P.Prebuy == 0 || b.worthSkipping(s, tag)) {
		if s.Blind == 0 {
			b.skipRound, b.skipAnte, b.skippedSmall = s.Round, s.Ante, true
		}
		return Action{Kind: ASkipBlind, Why: "skip for " + tagNames[tag]}
	}
	return Action{Kind: ASelect}
}

func afterSaleFloor(s *State, i int) int {
	floor := s.debtFloor()
	if i >= 0 && s.Jokers[i].Kind == JCreditCard && !s.Jokers[i].Debuff {
		floor += 20
	}
	return floor
}

func (b *SearchBot) validContinuation(s *State, a Action) bool {
	var it Item
	switch a.Kind {
	case ABuyVoucher:
		return s.Phase == PhShop && a.Idx >= 0 && a.Idx < len(s.ShopV) && s.price(10, EdNone) <= s.Money-s.debtFloor()
	case ABuy:
		if s.Phase != PhShop || a.Idx < 0 || a.Idx >= len(s.Shop) {
			return false
		}
		it = s.Shop[a.Idx]
		if it.Cost > 0 && it.Cost > s.Money-s.debtFloor() {
			return false
		}
	case APick:
		if s.Phase != PhPack || a.Idx < 0 || a.Idx >= len(s.PackItems) {
			return false
		}
		it = s.PackItems[a.Idx]
	case APlay, ADiscard:
		if s.Phase != PhHand || len(a.Cards) < 1 || len(a.Cards) > 5 || (a.Kind == ADiscard && s.DiscLeft <= 0) {
			return false
		}
		for k, i := range a.Cards {
			if i < 0 || i >= len(s.Hand) || contains(a.Cards[:k], i) {
				return false
			}
		}
		return coversMarked(s.Hand, a.Cards)
	default:
		return true
	}
	if a.Kind == APick && it.Kind == ItCons {
		return s.CanUse(it.Cons, a.Cards)
	}
	return it.Kind != ItJoker || it.Joker.Ed == EdNeg || s.usedJ() < s.Slots
}

func longBonus(s *State, j *Joker) float64 {
	switch j.Kind {
	case JBlueprint, JBrainstorm:
		return .12
	case JCavendish, JTrio, JFamily, JTribe, JOrder, JCampfire, JSteelJoker, JBaron, JIdol, JBlackboard, JPhotograph, JCardSharp:
		if j.Kind == JTribe && s.Deck != DCheckered {
			return 0
		}
		if j.Kind == JIdol || j.Kind == JBaron || j.Kind == JFamily {
			return 0
		}
		return .09
	case JHologram, JConstellation, JThrowback, JMadness:
		return .19
	case JSupernova, JGreenJoker, JSquare, JCastle, JWee, JTrousers, JFlash, JRedCard:
		return .06
	}
	return 0
}
