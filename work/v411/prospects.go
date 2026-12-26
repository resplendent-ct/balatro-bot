package main

import "math"

// Count a lasting upgrade more highly when it can use the same hand that
// the deck can actually make. This is evaluated separately from the score
// of the very next blind.
func (m *market) prospects(t *State, c *core) float64 {
	if m.rounds <= 0 {
		return 0
	}
	see := unit(m.rounds/7) * (1 - .55*m.stress)
	main := engineHand(t)
	blue, purple, gold, glass := 0, 0, 0, 0
	for _, cards := range [][]Card{t.Draw, t.Hand, t.Gone} {
		for _, card := range cards {
			if card.Seal == SBlue {
				blue++
			}
			if card.Seal == SPurple {
				purple++
			}
			if card.Enh == EGold {
				gold++
			}
			if card.Enh == EGlass {
				glass++
			}
		}
	}
	likely := unit(c.now.freq[main] / float64(max(1, t.roundHands())) * 1.5)
	v := 0.
	for i := range t.Jokers {
		j := &t.Jokers[i]
		if j.Debuff {
			continue
		}
		r := 0.
		switch j.Kind {
		case JBurnt:
			r = .12 + .15*likely
			if t.roundDisc() == 0 || t.hasJ(JBurglar) {
				r = -.62
			}
		case JSpace:
			r = .04 + .1*likely
		case JSupernova:
			r = .12 * likely
		case JGreenJoker:
			if t.roundHands() >= 4 {
				r = .17
			}
		case JRunner:
			if t.hasJ(JShortcut) || t.hasJ(JFourFingers) {
				r = .16
			}
		case JFortuneTeller:
			r = .04 + .06*float64(min(purple, 2))
			if t.hasJ(JCartomancer) || t.hasJ(JVagabond) {
				r += .11
			}
		case JConstellation:
			r = .09 + .08*float64(min(blue, 3))
			if t.Vouchers[VTelescope] || t.hasJ(JAstronomer) {
				r += .12
			}
		case JHologram:
			r = .17
		case JThrowback:
			r = .11
		case JPhotograph:
			if t.hasJ(JHangingChad) || t.hasJ(JSockAndBuskin) {
				r = .28
			}
			if t.Deck == DAbandoned {
				r = -.43
			}
		case JHangingChad:
			r = .085 + .045*float64(min(glass, 3))
		case JCertificate:
			r = .12
		case JMime:
			r = .037 * float64(min(blue+gold, 6))
		case JBlueprint, JBrainstorm:
			r = .16
		case JDna:
			if blue+gold+glass >= 2 {
				r = .17
			}
		case JCardSharp:
			r = .15 * likely
		case JBlackboard:
			if main == Flush && t.Deck == DCheckered {
				r = .10
			}
		case JLuckyCat:
			if t.hasJ(JHangingChad) || t.hasJ(JOops) {
				r = .09
			}
		case JMadness:
			r = -.10
			for _, other := range t.Jokers {
				if other.Kind != JMadness && !other.Eternal && (other.Kind == JBlueprint || other.Kind == JBrainstorm || other.Kind == JHologram || other.Kind == JConstellation) {
					r -= .38
				}
			}
		case JTrading, JMail, JCastle, JYorick:
			if t.hasJ(JBurglar) {
				r = -.5
			}
		case JFlash:
			if t.Money < 10 && t.Ante < 4 {
				r = -.105
			}
		case JIdol, JFlowerPot:
			if t.Ante < 6 {
				r = -.15
			}
		case JToTheMoon:
			if t.Deck == DGreen {
				r = -.55
			}
		}
		if j.Perish > 0 {
			r *= .16
		}
		v += r
	}
	return see * v
}

// Bones saves a blind only above a quarter of its score. Luchador must be
// sellable. Keep enough room for a sale against Verdant Leaf.
func (m *market) rescueValue(t *State, c *core) float64 {
	if t.Blind != 2 && !t.hasJ(JMrBones) {
		return 0
	}
	sellable, luchador := false, false
	for _, j := range t.Jokers {
		if j.Eternal {
			continue
		}
		sellable = true
		if j.Kind == JLuchador && !j.Debuff {
			luchador = true
		}
	}
	v := 0.
	if t.Blind == 2 && t.boss() != BNone {
		if t.boss() == BVerdant && !sellable {
			v -= 1.1
		}
		if luchador {
			v += math.Min(1.5, math.Max(0, c.now.mean-meanLog(c.atBoss)+c.bossCut+math.Log(t.needFor(t.Ante, 2, t.Boss)/t.needFor(t.Ante, 2, BNone)))) * .83
		}
	}
	if !t.hasJ(JMrBones) {
		return v
	}
	xs := c.now.lnT
	n := math.Log(t.needFor(t.Ante, t.Blind, BNone))
	if t.Blind == 2 {
		xs = c.atBoss
		n = math.Log(t.needFor(t.Ante, 2, t.Boss)) + c.bossCut
	}
	saves := 0.
	for _, x := range xs {
		saves += logistic((n-x)*7) * logistic((x-n+math.Log(4))*7)
	}
	return v + (.28+1.35*m.late)*saves/float64(max(1, len(xs)))
}

// The opening has just three plays on Black Deck. Skip only for a specific
// payoff, and never give up both early shops before seeing any cards.
func (b *SearchBot) openingRisk(s *State, tag Tag, v, cost float64) (float64, float64) {
	if s.Round == 0 && s.Blind == 1 {
		return 0, cost
	}
	if s.Deck == DBlack && s.Ante == 1 && s.Blind == 0 {
		switch tag {
		case TagCoupon, TagInvestment, TagHolo, TagFoil, TagRare, TagBuffoon, TagCharm, TagTopup:
		default:
			v *= .44
		}
	}
	if s.Ante == 1 && s.Blind == 1 && s.usedJ() == 0 && s.Deck != DCheckered && tag != TagBuffoon && tag != TagTopup {
		v *= .35
	}
	if tag == TagJuggle && s.Blind == 1 && (s.Boss == BNeedle || s.Boss == BManacle) {
		v = 14
	}
	if s.hasJ(JThrowback) && s.Ante <= 6 && s.Blind == 0 {
		v += 3
	}
	if s.hasJ(JConstellation) || s.hasJ(JHologram) {
		cost += 1.4
	}
	if s.hasJ(JBurglar) {
		cost += 3
	}
	if s.Deck == DGreen {
		cost += 3
	}
	return v, cost
}
