package main

import "math"

// A reusable source of either half of the score is especially useful in the
// first few antes. Later a flat bonus is relatively easy to replace.
func (m *market) synergy(s *State) float64 {
	g := 0.
	whole := unit(m.rounds / 6)
	for i := range s.Jokers {
		j := &s.Jokers[i]
		if j.Debuff {
			continue
		}
		x := 0.
		switch j.Kind {
		case JMail:
			x = .11
		case JTrading:
			x = .045
		case JRocket, JGolden, JSatellite, JCloud9:
			x = .05
		case JCastle:
			x = .11
		case JCertificate:
			x = .25
		case JCartomancer:
			x = .09
		case JBurglar:
			if s.hasJ(JBlueprint) || s.hasJ(JBrainstorm) {
				x = .45
			}
		case JBurnt:
			x = .18
		case JSpace:
			x = .13
		case JHologram:
			x = .13
			if s.hasJ(JCertificate) || s.hasJ(JDna) || s.hasJ(JMarble) {
				x += .24
			}
		case JConstellation:
			x = .20
		case JCampfire:
			x = .14
		case JSquare, JRunner, JWee:
			x = .075
		case JSupernova, JGreenJoker, JFlash, JRedCard:
			x = .045
		case JPhotograph:
			x = .09
			if s.hasJ(JHangingChad) {
				x += .42
			}
			if s.hasJ(JSockAndBuskin) {
				x += .16
			}
		case JHangingChad:
			x = .13
		case JAncient:
			// Its suit moves between rounds. Do not build around this round's match.
			if s.Deck == DCheckered {
				x = -.19
			}
		case JMadness:
			if s.Stake >= 3 {
				for k := range s.Jokers {
					if s.Jokers[k].Eternal && k != i {
						x += .11
					}
				}
			}
		case JBlackboard:
			if s.Deck != DCheckered {
				x = .17
			}
		case JCardSharp:
			x = .16
		case JThrowback:
			x = .10
		case JMrBones:
			x = .12
		case JStencil:
			if s.usedJ() >= s.Slots-1 {
				x = -.18
			}
		case JInvisible:
			if j.Eternal {
				x = -.24
			}
		case JGrosMichel:
			x = .11
		}
		if j.Perish > 0 {
			x *= .32
		}
		g += x
	}
	return g * whole * (1 - .66*m.stress)
}

// Charge for tying up the last non-eternal slot; allow temporary cards to
// bridge the next boss. A scoreless Eternal Rental needs a long-term purpose.
func (m *market) commitment(s *State) float64 {
	eternal := 0
	rental := 0
	for i := range s.Jokers {
		j := &s.Jokers[i]
		if j.Eternal && j.Ed != EdNeg {
			eternal++
		}
		if j.Rental && j.Eternal {
			rental++
		}
	}
	return -unit(m.rounds/8) * (.115*float64(max(0, eternal+3-s.Slots)) + .14*float64(rental))
}

func (m *market) tacticalTarot(k CKind, cost int) float64 {
	s := m.s
	future := unit(m.rounds / 5)
	g := 0.
	if isTarot(k) && s.hasJ(JFortuneTeller) {
		g += .055
	}
	switch k {
	case TMagician:
		g += .045 * future
	case TDevil:
		g += .135 * future
	case TJustice:
		g += .075 * (1 + .4*m.stress)
	case TChariot:
		g += .055
	case TDeath, XCryptid:
		if cost == 0 && len(s.Hand) > 0 {
			if idx, ok := m.b.targetsFor(s, k); ok {
				c := &s.Hand[idx[len(idx)-1]]
				g += math.Max(.0, m.single(*c)) * .92
			}
		} else {
			for i := range s.Draw {
				if s.Draw[i].Seal == SBlue || s.Draw[i].Enh == EGold {
					g += .075 * future
					break
				}
			}
		}
	case XTrance:
		g += .31 * future
	case XMedium:
		g += .075 * future
	case XImmolate:
		g += .10 * future
	case XEctoplasm:
		if s.HandSize <= 7 {
			return -1
		}
		if s.usedJ() >= s.Slots-1 {
			g += .13
		}
	case XGrim, XFamiliar, XIncantation:
		if s.hasJ(JHologram) {
			g += .45
		}
	case TEmperor, THighPriestess:
		if s.usedC() >= s.CSlots && cost == 0 {
			g -= .39
		}
	case THermit, TTemperance:
		g += .028 * future
	}
	return g
}

func (b *SearchBot) bossThreat(s *State) float64 {
	if s.hasJ(JChicot) || s.BossOff {
		return 0
	}
	switch s.Boss {
	case BViolet:
		return 1.1
	case BWall, BFlint:
		return .70
	case BNeedle:
		return .66
	case BEye:
		if s.Deck == DCheckered || s.Hands[engineHand(s)].Level >= 4 {
			return .65
		}
		return .26
	case BPlant, BMark:
		if s.hasJ(JPhotograph) || s.hasJ(JPareidolia) || s.hasJ(JTriboulet) || s.hasJ(JBaron) {
			return .93
		}
		if s.Deck != DAbandoned {
			return .28
		}
	case BGoad, BHead:
		if s.Deck == DCheckered {
			return .57
		}
	case BFish:
		return .37
	case BTooth, BOx:
		return .32
	case BCrimson:
		return .36
	case BManacle, BHouse, BWater, BHook, BPillar:
		return .15
	}
	return 0
}

func (b *SearchBot) skipValue(s *State, tag Tag, value, cost float64) (float64, float64) {
	if tag == TagBoss && b.bossThreat(s) >= .55 {
		return 30, cost
	}
	if s.Round == 0 && s.Blind == 1 {
		return 0, cost
	}
	if s.Ante == 1 && s.Blind == 0 {
		switch tag {
		case TagHolo, TagFoil:
			value = 15
		case TagPoly:
			value = 9
		case TagCoupon:
			value = 18
		case TagRare:
			value = 12
		case TagUncommon:
			value = 8
		case TagCharm:
			value = 9
		}
	}
	if s.Ante == 1 && s.Blind == 1 && s.Round > 0 {
		if s.Deck == DCheckered || s.usedJ() > 0 {
			cost -= 2
		}
	}
	blues, hold := 0, 0
	for _, c := range s.Draw {
		if c.Seal == SBlue {
			blues++
		}
		if c.Enh == EGold || c.Seal == SPurple {
			hold++
		}
	}
	cost += math.Min(5, 1.5*float64(blues)+.75*float64(hold))
	if s.hasJ(JBurnt) || s.hasJ(JGreenJoker) || s.hasJ(JCertificate) || s.hasJ(JSpace) {
		cost += 3
	}
	if tag == TagMeteor && s.Deck == DCheckered {
		value += 3
	}
	if tag == TagStandard && s.hasJ(JHologram) {
		value += 4
	}
	if tag == TagInvestment && s.Ante >= 7 {
		value = 0
	}
	if s.hasJ(JThrowback) {
		value += 3
	}
	if s.hasJ(JMadness) {
		value *= .2
	}
	if s.Blind == 1 && b.bossThreat(s) > .48 && tag != TagBoss {
		value *= .35
	}
	for _, t := range s.Pending {
		if t == TagDouble && tag != TagDouble {
			value += 9
		}
	}
	return value, cost
}

// Discard unusable consumables before they prevent an end-of-round planet.
// Selling a card also feeds Campfire until the next boss.
func (m *market) sellConsumable() int {
	s := m.s
	if len(s.Cons) == 0 {
		return -1
	}
	for i, c := range s.Cons {
		if s.usedC() < s.CSlots {
			continue
		}
		switch c.Kind {
		case TFool:
			if s.LastTP == CNone || s.LastTP == TFool {
				continue
			}
			if !m.b.wantUse(s, c.Kind) && s.Ante >= 6 {
				return i
			}
		case TWheel:
			if !s.CanUse(c.Kind, nil) && s.usedJ() >= s.Slots {
				return i
			}
		case TJudgement, XWraith:
			if s.usedJ() >= s.Slots {
				return i
			}
		case XHex, XAnkh:
			if len(s.Jokers) > 1 {
				return i
			}
		}
	}
	return -1
}

// Use a paid Boss Blind reroll only when it is legal and the current
// matchup looks substantially worse than an ordinary boss. The next boss
// is unknown. The bot never rerolls an already disabled blind.
func (b *SearchBot) changeBoss(s *State) bool {
	if b.P.Post <= 0 || s.Blind != 2 || s.BossRolls > 0 || s.Money-s.debtFloor() < 10 ||
		!(s.Vouchers[VDirectorsCut] || s.Vouchers[VRetcon]) || s.BossOff || s.hasJ(JChicot) || s.hasJ(JLuchador) {
		return false
	}
	threat := b.bossThreat(s)
	if threat < .30 {
		return false
	}
	m := b.startMarket(s)
	return (m.boss < .30 && m.normal-m.boss > .30) || (m.boss < .70 && threat > .57 && s.Money >= 28)
}

// Money can also be part of the scoring engine. A reroll that leaves one
// fewer Bootstraps tier or weakens Bull costs more than the lost interest.
// Joker and planet comparisons already score the exact post-purchase total.
func (m *market) spendScore(n int) float64 {
	if n == 0 || !(m.s.hasJ(JBull) || m.s.hasJ(JBootstraps)) {
		return 0
	}
	t := *m.s
	t.Money -= n
	return m.base - m.quality(&t, m.v.core(&t, m.h, m.p.Deals))
}

func growCampfire(t *State) {
	for k := range t.Jokers {
		j := &t.Jokers[k]
		if j.Kind == JCampfire && !j.Debuff {
			j.N += .25
		}
	}
}

func (s *State) fuel(k CKind) bool {
	if !s.hasJ(JCampfire) {
		return false
	}
	if isPlanet(k) {
		return planetHand[k] != engineHand(s) && !s.hasJ(JConstellation) && !s.Vouchers[VObservatory]
	}
	switch k {
	case THermit, TTemperance, TFool, TJustice, TDeath, TChariot, TDevil, TEmperor, XTrance, XDejaVu, XCryptid, XBlackHole, XSoul:
		return false
	}
	return isTarot(k) && !s.hasJ(JFortuneTeller)
}

// A purchased low-value consumable can be sold once before the boss for
// Campfire. Never include future shop stock or a chain of speculative trades.
func (m *market) campfireDeal(k CKind, cost int) float64 {
	if !m.s.fuel(k) {
		return -1
	}
	pay := cost - max(1, m.s.price(consBase(k), EdNone)/2)
	if pay > 0 && m.s.Money-cost < 5 && m.stress < .55 {
		return -1
	}
	return m.delta(func(t *State) { t.Money -= pay; growCampfire(t) })
}
