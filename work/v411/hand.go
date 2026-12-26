package main

import "math/bits"

// Hand flags changed by Jokers.
type handFlags struct {
	four, shortcut, smeared, splash bool
}

func suitGroup(s Suit) uint8 { // smeared: spades+clubs, hearts+diamonds
	return s & 1
}

// flushSuit reports whether a card counts as suit s when looking for a Flush.
// A debuffed card still counts by its printed suit; a debuffed Wild card does not act as wild.
func flushSuit(c *Card, s Suit, smeared bool) bool {
	if c.Enh == EStone {
		return false
	}
	if c.Enh == EWild && !c.Debuff {
		return true
	}
	if smeared {
		return suitGroup(c.Suit) == suitGroup(s)
	}
	return c.Suit == s
}

// isSuit is the check used by suit effects (debuffed cards have no suit).
func isSuit(c *Card, s Suit, smeared bool) bool {
	return !c.Debuff && flushSuit(c, s, smeared)
}

const (
	hasPair     = 1 << Pair
	hasTwoPair  = 1 << TwoPair
	hasTrips    = 1 << Trips
	hasStraight = 1 << Straight
	hasFlush    = 1 << Flush
	hasQuads    = 1 << Quads
)

// classify finds the poker hand of 1..5 played cards. contains is a bitmask of all hand types
// contained in it, and mask marks the cards that score.
func classify(cards []Card, fl handFlags) (ht HandType, contains uint16, mask uint8) {
	var rankMask [15]uint8
	var present uint32
	var stones uint8
	var all uint8
	for i := range cards {
		c := &cards[i]
		all |= 1 << i
		if c.Enh == EStone {
			stones |= 1 << i
			continue
		}
		rankMask[c.Rank] |= 1 << i
		present |= 1 << c.Rank
	}
	n := len(cards)
	need := 5
	if fl.four {
		need = 4
	}
	// groups
	var m5, m4, m3, p1, p2 uint8
	var hi uint8
	for p := present; p != 0; {
		r := 31 - bits.LeadingZeros32(p)
		p &^= 1 << r
		m := rankMask[r]
		if hi == 0 {
			hi = m & -m
		}
		switch bits.OnesCount8(m) {
		case 5:
			m5 = m
		case 4:
			m4 = m
		case 3:
			m3 = m
		case 2:
			if p1 == 0 {
				p1 = m
			} else {
				p2 = m
			}
		}
	}
	var fMask, sMask uint8
	if n >= need {
		for s := Suit(0); s < 4; s++ {
			var m uint8
			for i := range cards {
				if flushSuit(&cards[i], s, fl.smeared) {
					m |= 1 << i
				}
			}
			if bits.OnesCount8(m) >= need {
				fMask = m
				break
			}
		}
		if bits.OnesCount32(present) >= need {
			run := 0
			var m uint8
			skipped, ok := false, false
			for j := 1; j <= 14; j++ {
				r := j
				if j == 1 {
					r = 14
				}
				if present&(1<<r) != 0 {
					run++
					skipped = false
					m |= rankMask[r]
				} else if fl.shortcut && !skipped && j != 14 {
					skipped = true
				} else {
					run = 0
					skipped = false
					if ok {
						break
					}
					m = 0
				}
				if run >= need {
					ok = true
				}
			}
			if ok {
				sMask = m
			}
		}
	}
	if fMask != 0 {
		contains |= hasFlush
	}
	if sMask != 0 {
		contains |= hasStraight
	}
	if m3|m4|m5 != 0 {
		contains |= hasTrips
	}
	if m4|m5 != 0 {
		contains |= hasQuads
	}
	if p1|m3|m4|m5 != 0 {
		contains |= hasPair
	}
	if p2 != 0 || (m3 != 0 && p1 != 0) {
		contains |= hasTwoPair
	}
	switch {
	case m5 != 0 && fMask != 0:
		ht, mask = FlushFive, m5
	case m3 != 0 && p1 != 0 && fMask != 0:
		ht, mask = FlushHouse, m3|p1
	case m5 != 0:
		ht, mask = FiveKind, m5
	case fMask != 0 && sMask != 0:
		ht, mask = StraightFlush, fMask|sMask
	case m4 != 0:
		ht, mask = Quads, m4
	case m3 != 0 && p1 != 0:
		ht, mask = FullHouse, m3|p1
	case fMask != 0:
		ht, mask = Flush, fMask
	case sMask != 0:
		ht, mask = Straight, sMask
	case m3 != 0:
		ht, mask = Trips, m3
	case p2 != 0:
		ht, mask = TwoPair, p1|p2
	case p1 != 0:
		ht, mask = Pair, p1
	default:
		ht, mask = HighCard, hi
		if hi == 0 && n > 0 {
			mask = 1
		}
	}
	contains |= 1 << ht
	if fl.splash {
		mask = all
	} else {
		mask |= stones
	}
	return
}
