package main

// Different abilities resolve at different times. Point every active copy at
// one target during that window, then return to the scoring order. Rearranging
// never changes a Joker's counter or the set of cards the player actually owns.
func (s *State) copies() int {
	return s.countJ(JBlueprint) + s.countJ(JBrainstorm)
}

func (s *State) pointAt(target JokerKind, base []int) []int {
	if !s.hasJ(target) || jokerTable[target].NoCopy || s.copies() == 0 {
		return base
	}
	var blueprint, brainstorm, rest []int
	idx := -1
	for _, k := range base {
		j := &s.Jokers[k]
		switch {
		case j.Kind == target && !j.Debuff && idx == -1:
			idx = k
		case j.Kind == JBlueprint && !j.Debuff:
			blueprint = append(blueprint, k)
		case j.Kind == JBrainstorm && !j.Debuff:
			brainstorm = append(brainstorm, k)
		default:
			rest = append(rest, k)
		}
	}
	if idx < 0 {
		return base
	}
	out := append(blueprint, idx)
	out = append(out, rest...)
	return append(out, brainstorm...)
}

func (s *State) roundOrder(base []int) []int {
	if s.copies() == 0 {
		return base
	}
	switch {
	case s.hasJ(JBurglar) && s.boss() != BNeedle:
		return s.pointAt(JBurglar, base)
	case s.hasJ(JCertificate):
		return s.pointAt(JCertificate, base)
	case s.hasJ(JCartomancer) && s.CSlots-s.usedC() > s.countJ(JCartomancer):
		return s.pointAt(JCartomancer, base)
	case s.hasJ(JRiffRaff) && s.Slots-s.usedJ() > 2*s.countJ(JRiffRaff):
		return s.pointAt(JRiffRaff, base)
	case s.hasJ(JMarble) && (s.hasJ(JHologram) || s.hasJ(JStone)):
		return s.pointAt(JMarble, base)
	}
	return base
}

func changedOrder(o []int) bool {
	for i, x := range o {
		if i != x {
			return true
		}
	}
	return false
}

func (s *State) rewardOrder(a Action) ([]int, bool) {
	if s.JHidden || s.copies() == 0 || (a.Kind != ADiscard && a.Kind != APlay) {
		return nil, false
	}
	identity := make([]int, len(s.Jokers))
	for i := range identity {
		identity[i] = i
	}
	at := func(k JokerKind) ([]int, bool) {
		o := s.pointAt(k, identity)
		return o, changedOrder(o)
	}
	if a.Kind == ADiscard {
		if s.DiscUsed == 0 && s.hasJ(JBurnt) {
			return at(JBurnt)
		}
		for _, i := range a.Cards {
			c := s.Hand[i]
			if c.Down || c.Debuff || c.Enh == EStone {
				continue
			}
			for _, j := range s.Jokers {
				if j.Kind == JMail && !j.Debuff && j.T == c.Rank {
					return at(JMail)
				}
			}
		}
		return nil, false
	}
	if faceDown(s, a.Cards) {
		return nil, false
	}
	if s.PlayedRound == 0 && len(a.Cards) == 1 && s.hasJ(JDna) && s.HandsLeft >= 2 && s.boss() != BMouth {
		c := &s.Hand[a.Cards[0]]
		if extraCardValue(s, c) >= 2.8 {
			env := s.NewEnv(s.HandsLeft-1, s.DiscLeft)
			pl, held := s.take(a.Cards)
			if env.previewPlay(pl, held, nil, nil) < s.Need-s.Chips {
				return at(JDna)
			}
		}
	}
	if !s.hasJ(JMime) {
		return nil, false
	}
	pl, held := s.take(a.Cards)
	for _, c := range held {
		if c.Down || c.Debuff || (c.Enh != EGold && (c.Seal != SBlue || s.CSlots-s.usedC() < 3)) {
			continue
		}
		o, ok := at(JMime)
		if !ok {
			break
		}
		js := make([]Joker, len(o))
		for i, k := range o {
			js[i] = s.Jokers[k]
		}
		e := s.NewEnv(s.HandsLeft-1, s.DiscLeft)
		e.setJokers(js)
		if !randomEnv(e, pl) && e.previewPlay(pl, held, nil, nil) >= s.Need-s.Chips {
			return o, true
		}
		break
	}
	return nil, false
}

func extraCardValue(s *State, c *Card) float64 {
	if c.Down || c.Debuff {
		return 0
	}
	v := -.4
	if s.hasJ(JHologram) {
		v += 4
	}
	if c.Seal == SBlue {
		v += 8
	}
	if c.Seal == SRed || c.Seal == SPurple {
		v += 2.8
	}
	if c.Enh == EGold || c.Enh == ESteel || c.Enh == EGlass {
		v += 4
	}
	if c.Ed != EdNone {
		v += 2
	}
	if c.Rank == 13 && (s.hasJ(JBaron) || s.hasJ(JTriboulet)) {
		v += 3
	}
	if s.hasJ(JWee) && c.Rank == 2 {
		v += 3
	}
	return v
}

// Single-card opening plays can create a second copy of a strong card, or
// exchange a plain six for a spectral card. The ordinary survival check still
// decides whether the spare hand can be afforded.
func openingPlays(s *State, e *Env, add func(option)) {
	if s.PlayedRound != 0 || s.HandsLeft < 2 || (s.boss() == BMouth && engineHand(s) != HighCard) || (!s.hasJ(JDna) && !s.hasJ(JSixthSense)) {
		return
	}
	best, bv := -1, 0.
	for i := range s.Hand {
		c := &s.Hand[i]
		if c.Down || c.Debuff {
			continue
		}
		v := 0.
		if s.hasJ(JDna) {
			v += extraCardValue(s, c)
		}
		if s.hasJ(JSixthSense) && c.Rank == 6 && c.Enh == ENone && c.Seal == SNone && c.Ed == EdNone && s.usedC() < s.CSlots {
			v += 3.7
		}
		if v > bv {
			best, bv = i, v
		}
	}
	if best >= 0 {
		idx := []int{best}
		pl, held := s.take(idx)
		add(option{act: APlay, cards: idx, score: e.previewPlay(pl, held, nil, nil), kind: HighCard, why: "first hand ability"})
	}
}
