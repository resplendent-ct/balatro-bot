package main

import "math"

// A generated planet is useful only if a slot is empty when the last
// hand scores. An unplayable tarot can be sold without losing that level.
func (s *State) wantsBlueSlot() bool {
	if s.usedC() < s.CSlots || s.Ante >= 8 && s.Blind == 2 && !s.Endless {
		return false
	}
	for i := range s.Hand {
		c := &s.Hand[i]
		if !c.Down && !c.Debuff && c.Seal == SBlue {
			return true
		}
	}
	return false
}

func (b *SearchBot) clearForBlue(s *State) (Action, bool) {
	if !s.wantsBlueSlot() {
		return Action{}, false
	}
	for i, c := range s.Cons {
		if c.Neg {
			continue
		}
		switch c.Kind {
		case TJudgement, XWraith:
			if s.usedJ() < s.Slots {
				continue
			}
		case TWheel:
			if s.CanUse(TWheel, nil) {
				continue
			}
		case XHex, XAnkh:
			if len(s.Jokers) < 2 {
				continue
			}
		case TFool:
			if b.wantUse(s, TFool) || s.LastTP == THermit || s.LastTP == TTemperance {
				continue
			}
		default:
			continue
		}
		return Action{Kind: ASellCons, Idx: i, Why: "leave room for a blue seal"}, true
	}
	return Action{}, false
}

// Prefer copying a blue seal or another durable upgrade. Preserve the
// recipient's left-to-right position because Death copies right to left.
func (b *SearchBot) deathPair(s *State, e *Env, main HandType) ([]int, bool) {
	best, delta := []int(nil), 0.
	for x := 0; x < len(s.Hand); x++ {
		a := &s.Hand[x]
		if a.Down || a.Seal != SNone || a.Ed != EdNone || a.Enh == EGold || a.Enh == ESteel {
			continue
		}
		for y := x + 1; y < len(s.Hand); y++ {
			c := &s.Hand[y]
			if c.Down {
				continue
			}
			g := deckWorth(e, c, main) - deckWorth(e, a, main)
			if s.Deck == DCheckered && c.Suit < Clubs && a.Suit >= Clubs {
				g += 36
			}
			if c.Seal == SBlue {
				g += 155
			}
			if c.Enh == EGold {
				g += 50
			}
			if c.Rank == 13 && s.hasJ(JBaron) {
				g += 85
			}
			if g > delta {
				delta = g
				best = []int{x, y}
			}
		}
	}
	if s.Phase == PhHand && s.Ante < 8 && s.HandsLeft > 1 && s.usedC() < s.CSlots && delta < 60 {
		return nil, false
	}
	return best, len(best) > 0
}

// Glass can be held until it changes the outcome of the current hand.
// Check each legal target with the same scoring rules used for a real play.
// A multiplier on a kicker that does not score contributes nothing.
func (b *SearchBot) glassNow(s *State) ([]int, bool) {
	e := s.NewEnv(s.HandsLeft-1, s.DiscLeft)
	plays := b.allPlays(s, e)
	if len(plays) == 0 {
		return nil, false
	}
	b.fineOrder(s, e, plays)
	need := s.Need - s.Chips
	top := plays[0].score
	if top >= need && !s.wantsBlueSlot() {
		return nil, false
	}
	best, at := top, -1
	for _, o := range plays {
		if o.score < top*.08 {
			continue
		}
		pl, held := s.take(o.cards)
		_, _, mask := classify(pl, e.fl)
		for pos, x := range o.cards {
			c := &pl[pos]
			if c.Down || c.Debuff || c.Enh != ENone || mask&(1<<pos) == 0 {
				continue
			}
			c.Enh = EGlass
			g := e.previewPlay(pl, held, nil, nil)
			if pos != 0 && s.hasJ(JHangingChad) {
				pl[0], pl[pos] = pl[pos], pl[0]
				g = math.Max(g, e.previewPlay(pl, held, nil, nil))
				pl[0], pl[pos] = pl[pos], pl[0]
			}
			c.Enh = ENone
			if g > best {
				best, at = g, x
			}
		}
	}
	if at < 0 {
		return nil, false
	}
	if s.HandsLeft > 1 && !s.wantsBlueSlot() && best < need && top*float64(s.HandsLeft) >= 1.22*need {
		return nil, false
	}
	return []int{at}, true
}

// Spending the last few dollars while holding The Hermit can lock up both
// the funds and the slot for several rounds. It can also cost an entire
// Boss if Bull or Bootstraps is supplying the missing points.
func hermitNow(s *State) bool {
	if s.Money <= 0 {
		return false
	}
	if s.Money >= 18 || (s.Blind == 2 && s.Ante >= 8) {
		return true
	}
	if s.Phase == PhShop {
		if s.Money >= 12 && (s.usedC() >= s.CSlots || s.Blind == 2 || s.Slots-s.usedJ() >= 2) {
			return true
		}
		return s.Ante >= 5 && s.Money >= 9
	}
	return s.Money >= 5 && (s.hasJ(JBull) || s.hasJ(JBootstraps) || s.wantsBlueSlot())
}

func (m *market) redCardBonus() float64 {
	if !m.s.hasJ(JRedCard) {
		return 0
	}
	return .02 + math.Max(0, m.delta(func(t *State) {
		for i := range t.Jokers {
			if t.Jokers[i].Kind == JRedCard && !t.Jokers[i].Debuff {
				t.Jokers[i].N += 3
			}
		}
	}))
}

// A Soul or Judgement inside a pack can be chosen after selling a weak
// non-eternal Joker. The identity of the new Joker is unknown.
func (m *market) roomForSummon(k CKind) (float64, int) {
	if k != XSoul && k != TJudgement {
		return -1, -1
	}
	s := m.s
	if s.usedJ() < s.Slots || s.hasJ(JMadness) {
		return -1, -1
	}
	reward := .17
	if k == XSoul {
		reward = .67
	}
	best, choice := 0., -1
	for i, j := range s.Jokers {
		if j.Eternal || j.Ed == EdNeg || (j.Kind == JInvisible && j.N >= 2) {
			continue
		}
		if v := m.sell(i) + reward; v > best {
			choice = i
			best = v
		}
	}
	if choice < 0 {
		return -1, -1
	}
	return best, choice
}
