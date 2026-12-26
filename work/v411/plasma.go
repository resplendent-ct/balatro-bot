package main

// The Plasma deck balances chips and Mult. Flat chips can carry its
// first rounds, and a growing chip source stays useful until the build
// can actually multiply its Mult repeatedly. The score simulation still
// evaluates both paths and takes precedence when a blind is at risk.
func (m *market) plasmaPlan(t *State, generic float64) float64 {
	if t.Deck != DPlasma || m.p.PlasmaPlan <= 0 || m.rounds <= 0 {
		return generic
	}
	chips, multipliers := 0., 0
	for _, j := range t.Jokers {
		if j.Debuff {
			continue
		}
		v := 0.
		switch j.Kind {
		case JWee:
			v = .4
			if t.hasJ(JHack) || t.hasJ(JHangingChad) {
				v += .2
			}
		case JCastle:
			if t.roundDisc() > 0 && !t.hasJ(JBurglar) {
				v = .38
			}
		case JStuntman:
			v = .34
		case JSquare:
			v = .27
		case JRunner:
			v = .19
		case JBull:
			v = .08 + .21*unit(float64(t.Money)/36)
		case JStone:
			if t.hasJ(JMarble) {
				v = .24
			}
		case JBlueJoker, JArrowhead, JOddTodd, JHiker:
			v = .065
		case JBlueprint, JBrainstorm:
			v = .24
		case JPhotograph:
			if t.hasJ(JHangingChad) || t.hasJ(JSockAndBuskin) {
				multipliers += 2
			}
		case JCavendish, JTrio, JFamily, JCardSharp, JOrder, JAcrobat, JBaron, JAncient:
			multipliers++
		case JHologram, JConstellation, JThrowback, JMadness, JSteelJoker, JLuckyCat, JCampfire:
			if j.N >= 1.7 {
				multipliers++
			}
		}
		if j.Perish > 0 {
			v *= .27
		}
		chips += v
	}
	shift := .76
	if multipliers >= 2 {
		shift = .22
	}
	return generic + unit(m.p.PlasmaPlan)*shift*(chips*unit(m.rounds/7)*(1-.52*m.stress)-generic)
}
