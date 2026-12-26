package main

// A shop reward is delayed until the *next* shop. In particular the cash
// from skipping the last Big Blind will not normally buy anything before
// the run is decided. Give up that shop only for an immediate advantage.
func (b *SearchBot) worthSkipping(s *State, tag Tag) bool {
	if tag == TagBoss || tag == TagJuggle {
		return true
	}
	immediate := false
	cash := false
	switch tag {
	case TagTopup, TagMeteor, TagCharm, TagBuffoon, TagEthereal, TagStandard, TagOrbital:
		immediate = true
	case TagHandy, TagGarbage, TagEconomy, TagSpeed:
		cash = true
		immediate = s.hasJ(JBull) || s.hasJ(JBootstraps)
	}
	if s.Ante < 3 {
		return true
	}
	last := s.Ante == 8 && s.Blind == 1 && !s.Endless
	if last && !immediate {
		return false
	}
	// Preserve a chance to spend an earlier tag. A multiplier that
	// increases on skip can change whether the next blind is viable.
	if s.hasJ(JThrowback) && !last {
		return true
	}
	if s.Money < 16 && !last && s.Blind == 0 {
		return true
	}
	m := b.startMarket(s)
	if last {
		if cash && immediate {
			return true
		}
		return m.normal < .18 && s.Money < 13 && (tag == TagMeteor || tag == TagBuffoon || tag == TagTopup)
	}
	if s.Blind == 1 && !immediate {
		if b.justSkipped(s) && (s.Money >= 16 || m.boss < .52) {
			return false
		}
		if m.boss < .24 && m.normal > .0 {
			return false
		}
	}
	// There is no need to lose a whole shop for even more cash when
	// the current build is short of the next target.
	if s.Money >= 28 && cash && !immediate && m.safe < .48 {
		return false
	}
	if s.Blind == 0 && !immediate && s.Money >= 20 && m.normal < .53 {
		return false
	}
	return true
}
func (b *SearchBot) justSkipped(s *State) bool {
	return s.Blind == 1 && b.skipRound == s.Round && b.skipAnte == s.Ante && b.skippedSmall
}
