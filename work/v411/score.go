package main

import "math"

// Env holds everything besides the cards that a score depends on. Build it once per decision
// with NewEnv, then call Score for every candidate play.
type Env struct {
	js                         []Joker
	eff                        []int8 // which Joker's ability slot i uses (Blueprint/Brainstorm resolved), -1 = none
	fl                         handFlags
	face                       bool    // Pareidolia
	prob                       float64 // 1, or 2 per Oops! All 6s
	hands                      [NumHands]HandInfo
	money                      int
	left                       int // hands left after this play
	disc                       int // discards left
	first                      bool
	played                     int // hands played this run before this one
	deckN                      int // cards left in the draw pile
	stones                     int
	steels                     int
	enhs                       int
	short                      int // cards below the starting deck size
	tarots                     int
	skips                      int
	slots                      int
	boss                       Boss
	plasma                     bool
	obs                        [NumHands]uint8 // Observatory: planets held for each hand
	mouth                      int8            // The Mouth: hand type already chosen, or -1
	planets                    int
	hasPer                     bool
	hasHeld                    bool
	freeC                      int     // free consumable slots
	spaces                     int     // Space Jokers, copies included
	bgChips, bgMult            float64 // growth assumed when judging a build in later antes
	per                        []int8  // slots whose ability works on each scored card
	rep                        []int8  // slots that retrigger scored cards
	early                      bool    // any Joker that changes before scoring
	mimes, stencils, baseballs int
	lists                      [32]int8
}

// Out collects side effects. In expected mode (rng nil) the amounts are averages.
type Out struct {
	Type     HandType
	Contains uint16
	Mask     uint8
	Chips    float64
	Mult     float64
	Money    float64
	Js       []Joker // Jokers after the hand
	Cards    [5]Card // played cards after the hand
	Broken   uint8   // glass cards that shattered
	Tarots   int
	Spectral int
	LevelUp  int // Space Joker level-ups
	Zero     bool
}

func resolveCopies(js []Joker, eff []int8) {
	n := len(js)
	for i := range js {
		j := i
		for step := 0; step <= n; step++ {
			if js[j].Debuff {
				j = -1
				break
			}
			if js[j].Kind == JBlueprint {
				if j+1 >= n {
					j = -1
					break
				}
				j++
				if jokerTable[js[j].Kind].NoCopy {
					j = -1
					break
				}
				continue
			}
			if js[j].Kind == JBrainstorm {
				if j == 0 || jokerTable[js[0].Kind].NoCopy {
					j = -1
					break
				}
				j = 0
				continue
			}
			break
		}
		if j >= 0 && (js[j].Kind == JBlueprint || js[j].Kind == JBrainstorm) {
			j = -1 // copies pointing at each other
		}
		eff[i] = int8(j)
	}
}

func isPerCard(k JokerKind) bool {
	switch k {
	case JGreedyJoker, JLustyJoker, JWrathfulJoker, JGluttenousJoker, J8Ball, JFibonacci, JScaryFace, JEvenSteven,
		JOddTodd, JScholar, JBusiness, JHiker, JPhotograph, JAncient, JWalkieTalkie, JSmiley, JTicket, JRoughGem,
		JBloodstone, JArrowhead, JOnyxAgate, JWee, JIdol, JTriboulet:
		return true
	}
	return false
}
func isHeld(k JokerKind) bool {
	switch k {
	case JRaisedFist, JBaron, JShootTheMoon, JReservedParking:
		return true
	}
	return false
}

func suitedJoker(k JokerKind) (Suit, bool) {
	switch k {
	case JGreedyJoker, JRoughGem:
		return Diamonds, true
	case JLustyJoker, JBloodstone:
		return Hearts, true
	case JWrathfulJoker, JArrowhead:
		return Spades, true
	case JGluttenousJoker, JOnyxAgate:
		return Clubs, true
	}
	return 0, false
}

func (e *Env) setJokers(js []Joker) {
	e.js = js
	if cap(e.eff) < len(js) {
		e.eff = make([]int8, len(js), len(js)+4)
	}
	e.eff = e.eff[:len(js)]
	resolveCopies(js, e.eff)
	e.fl = handFlags{}
	e.face = false
	e.prob = 1
	e.hasPer, e.hasHeld, e.spaces = false, false, 0
	e.per, e.rep = e.lists[0:0:16], e.lists[16:16:32]
	e.early, e.mimes, e.stencils, e.baseballs = false, 0, 0, 0
	for i := range js {
		if js[i].Debuff {
			continue
		}
		switch js[i].Kind {
		case JGreenJoker, JRideTheBus, JRunner, JTrousers, JSquare, JObelisk, JVampire, JMidasMask:
			e.early = true
		case JStencil:
			e.stencils++
		case JFourFingers:
			e.fl.four = true
		case JShortcut:
			e.fl.shortcut = true
		case JSmeared:
			e.fl.smeared = true
		case JSplash:
			e.fl.splash = true
		case JPareidolia:
			e.face = true
		case JOops:
			e.prob *= 2
		}
		if e.eff[i] >= 0 {
			k := js[e.eff[i]].Kind
			e.hasPer = e.hasPer || isPerCard(k)
			switch k {
			case JSpace:
				e.spaces++
				e.early = true
			case JTodoList:
				e.early = true
			case JHack, JSockAndBuskin, JHangingChad, JDusk, JSelzer:
				e.rep = append(e.rep, int8(i))
			case JMime:
				e.mimes++
			case JBaseball:
				e.baseballs++
			}
			if isPerCard(k) {
				e.per = append(e.per, int8(i))
			}
			e.hasHeld = e.hasHeld || isHeld(k)
		}
	}
}

func (e *Env) p(n float64) float64 {
	return math.Min(1, e.prob/n)
}

func (e *Env) isFace(c *Card) bool {
	if c.Debuff {
		return false
	}
	return e.face || (c.Enh != EStone && c.Rank >= 11 && c.Rank <= 13)
}

func has(contains uint16, h HandType) bool { return contains&(1<<h) != 0 }

// Score plays a hand. With rng nil it returns the exact expected score: Chips effects are never
// random, and random Mult effects are independent and linear in Mult, so averages multiply through.
// With an rng it rolls each chance the way a real hand would. out may be nil.
func (e *Env) Score(playedIn, held []Card, rng *RNG, out *Out) float64 {
	ht, contains, mask := classify(playedIn, e.fl)
	return e.scoreAs(playedIn, held, rng, out, cls{ht, contains, mask})
}

// cls is a hand's classification, kept so that repeated scoring can skip finding it again.
type cls struct {
	ht       HandType
	contains uint16
	mask     uint8
}

func (e *Env) scoreAs(playedIn, held []Card, rng *RNG, out *Out, c cls) float64 {
	if rng != nil || e.spaces == 0 {
		return e.score(playedIn, held, rng, out, -1, c)
	}
	// Space Joker raises Chips and Mult together, so average over the number of level-ups.
	p, n := e.p(4), e.spaces
	total, w := 0.0, math.Pow(1-p, float64(n))
	for k := 0; k <= n; k++ {
		if w > 0 {
			total += w * e.score(playedIn, held, nil, out, float64(k), c)
		}
		if p >= 1 {
			w = 0
			if k == n-1 {
				w = 1
			}
		} else {
			w *= float64(n-k) / float64(k+1) * p / (1 - p)
		}
	}
	return math.Floor(total)
}

func (e *Env) score(playedIn, held []Card, rng *RNG, out *Out, forced float64, pre cls) float64 {
	var pbuf [5]Card
	n := copy(pbuf[:], playedIn)
	played := pbuf[:n]
	ht, contains, mask := pre.ht, pre.contains, pre.mask
	if out != nil {
		*out = Out{Type: ht, Contains: contains, Mask: mask}
	}
	lvl := e.hands[ht]
	lvl.Played++
	lvl.PlayedRound++
	money := float64(e.money)
	earned := 0.0
	zero := false

	switch e.boss {
	case BPsychic:
		zero = n < 5
	case BEye:
		zero = lvl.PlayedRound > 1
	case BMouth:
		zero = e.mouth >= 0 && HandType(e.mouth) != ht
	case BArm:
		if lvl.Level > 1 {
			lvl.Level--
		}
	case BTooth:
		money -= float64(n)
		earned -= float64(n)
	case BOx:
		most := true
		for t := range e.hands {
			if HandType(t) != ht && e.hands[t].Played > e.hands[ht].Played {
				most = false
			}
		}
		if most && lvl.Played > 1 {
			if money > 0 {
				earned -= money
			}
			money = 0
		}
	}

	nj := len(e.js)
	var jbuf [16]Joker
	js := jbuf[:0]
	if nj <= 16 {
		js = jbuf[:nj]
	} else {
		js = make([]Joker, nj)
	}
	copy(js, e.js)

	if zero {
		if out != nil {
			out.Js = append(out.Js, js...)
			out.Cards = pbuf
			out.Zero = true
			out.Money = earned
		}
		return 0
	}

	// ---- effects before scoring (only the Joker itself, not its copies, grows) ----
	extraLvl := 0.0
	anyFace := false
	for i := 0; i < n && e.early; i++ {
		if mask&(1<<i) != 0 && e.isFace(&played[i]) {
			anyFace = true
		}
	}
	for i := range js {
		if !e.early {
			break
		}
		j := &js[i]
		if j.Debuff {
			continue
		}
		switch j.Kind {
		case JGreenJoker:
			j.N++
		case JRideTheBus:
			if anyFace {
				j.N = 0
			} else {
				j.N++
			}
		case JRunner:
			if has(contains, Straight) {
				j.N += 15
			}
		case JTrousers:
			if has(contains, TwoPair) {
				j.N += 2
			}
		case JSquare:
			if n == 4 {
				j.N += 4
			}
		case JObelisk:
			reset := true
			for t := range e.hands {
				if HandType(t) != ht && e.hands[t].Played >= lvl.Played {
					reset = false
				}
			}
			if reset {
				j.N = 1
			} else {
				j.N += 0.2
			}
		case JVampire:
			for c := 0; c < n; c++ {
				if mask&(1<<c) != 0 && played[c].Enh != ENone && !played[c].Debuff {
					j.N += 0.1
					played[c].Enh = ENone
				}
			}
		case JMidasMask:
			for c := 0; c < n; c++ {
				if mask&(1<<c) != 0 && e.isFace(&played[c]) {
					played[c].Enh = EGold
				}
			}
		}
		if ek := e.eff[i]; ek >= 0 {
			switch js[ek].Kind {
			case JSpace:
				if rng != nil && rng.P(e.p(4)) {
					extraLvl++
				}
			case JTodoList:
				if js[ek].T == ht {
					earned += 4
					money += 4
				}
			}
		}
	}
	if forced > 0 {
		extraLvl = forced
	}
	chips, mult := lvl.base(ht)
	if extraLvl > 0 {
		chips += extraLvl * handBases[ht].dc
		mult += extraLvl * handBases[ht].dm
	}
	if e.boss == BFlint {
		chips = math.Max(math.Floor(chips*0.5+0.5), 0)
		mult = math.Max(math.Floor(mult*0.5+0.5), 1)
	}

	// ---- played cards, left to right ----
	firstScoring, firstFace := -1, -1
	for i := 0; i < n; i++ {
		if mask&(1<<i) != 0 {
			if firstScoring < 0 {
				firstScoring = i
			}
			if firstFace < 0 && e.isFace(&played[i]) {
				firstFace = i
			}
		}
	}
	tarots := 0.0
	for i := 0; i < n; i++ {
		c := &played[i]
		if mask&(1<<i) == 0 || c.Debuff {
			continue
		}
		reps := 1
		if c.Seal == SRed {
			reps++
		}
		face := e.isFace(c)
		for _, k := range e.rep {
			switch js[e.eff[k]].Kind {
			case JHack:
				if c.Enh != EStone && c.Rank >= 2 && c.Rank <= 5 {
					reps++
				}
			case JSockAndBuskin:
				if face {
					reps++
				}
			case JHangingChad:
				if i == firstScoring {
					reps += 2
				}
			case JDusk:
				if e.left == 0 {
					reps++
				}
			case JSelzer:
				reps++
			}
		}
		stone := c.Enh == EStone
		for r := 0; r < reps; r++ {
			// the card itself
			if stone {
				chips += 50
			} else {
				chips += rankChips(c.Rank)
			}
			chips += float64(c.Bonus)
			switch c.Enh {
			case EBonus:
				chips += 30
			case EMult:
				mult += 4
			case ELucky:
				if rng == nil {
					mult += 20 * e.p(5)
					earned += 20 * e.p(15)
				} else {
					hit := false
					if rng.P(e.p(5)) {
						mult += 20
						hit = true
					}
					if rng.P(e.p(15)) {
						earned += 20
						money += 20
						hit = true
					}
					if hit {
						for k := range js {
							if js[k].Kind == JLuckyCat && !js[k].Debuff {
								js[k].N += 0.25
							}
						}
					}
				}
			case EGlass:
				mult *= 2
			}
			if c.Seal == SGold {
				earned += 3
				money += 3
			}
			switch c.Ed {
			case EdFoil:
				chips += 50
			case EdHolo:
				mult += 10
			case EdPoly:
				mult *= 1.5
			}
			if !e.hasPer {
				continue
			}
			for _, k := range e.per {
				ek := e.eff[k]
				j := &js[ek]
				switch j.Kind {
				case JGreedyJoker:
					if isSuit(c, Diamonds, e.fl.smeared) {
						mult += 3
					}
				case JLustyJoker:
					if isSuit(c, Hearts, e.fl.smeared) {
						mult += 3
					}
				case JWrathfulJoker:
					if isSuit(c, Spades, e.fl.smeared) {
						mult += 3
					}
				case JGluttenousJoker:
					if isSuit(c, Clubs, e.fl.smeared) {
						mult += 3
					}
				case JRoughGem:
					if isSuit(c, Diamonds, e.fl.smeared) {
						earned++
						money++
					}
				case JBloodstone:
					if isSuit(c, Hearts, e.fl.smeared) {
						if rng == nil {
							mult *= 1 + 0.5*e.p(2)
						} else if rng.P(e.p(2)) {
							mult *= 1.5
						}
					}
				case JArrowhead:
					if isSuit(c, Spades, e.fl.smeared) {
						chips += 50
					}
				case JOnyxAgate:
					if isSuit(c, Clubs, e.fl.smeared) {
						mult += 7
					}
				case JAncient:
					if isSuit(c, j.T, e.fl.smeared) {
						mult *= 1.5
					}
				case JIdol:
					if !stone && c.Rank == j.T && isSuit(c, j.T2, e.fl.smeared) {
						mult *= 2
					}
				case J8Ball:
					if !stone && c.Rank == 8 {
						if rng == nil {
							tarots += e.p(4)
						} else if rng.P(e.p(4)) {
							tarots++
						}
					}
				case JFibonacci:
					if !stone && (c.Rank == 14 || c.Rank == 2 || c.Rank == 3 || c.Rank == 5 || c.Rank == 8) {
						mult += 8
					}
				case JEvenSteven:
					if !stone && c.Rank <= 10 && c.Rank%2 == 0 {
						mult += 4
					}
				case JOddTodd:
					if !stone && (c.Rank == 14 || (c.Rank <= 9 && c.Rank%2 == 1)) {
						chips += 31
					}
				case JScholar:
					if !stone && c.Rank == 14 {
						chips += 20
						mult += 4
					}
				case JWalkieTalkie:
					if !stone && (c.Rank == 10 || c.Rank == 4) {
						chips += 10
						mult += 4
					}
				case JScaryFace:
					if face {
						chips += 30
					}
				case JSmiley:
					if face {
						mult += 5
					}
				case JBusiness:
					if face {
						if rng == nil {
							earned += 2 * e.p(2)
						} else if rng.P(e.p(2)) {
							earned += 2
							money += 2
						}
					}
				case JPhotograph:
					if i == firstFace {
						mult *= 2
					}
				case JTicket:
					if c.Enh == EGold {
						earned += 4
						money += 4
					}
				case JTriboulet:
					if !stone && (c.Rank == 12 || c.Rank == 13) {
						mult *= 2
					}
				case JHiker:
					c.Bonus += 5
				case JWee:
					if k == ek && !stone && c.Rank == 2 {
						j.N += 8
					}
				}
			}
		}
	}

	// ---- cards held in hand ----
	low := -1
	if e.hasHeld {
		for i := range held {
			if held[i].Enh != EStone && (low < 0 || held[i].Rank <= held[low].Rank) {
				low = i
			}
		}
	}
	mimes := e.mimes
	for i := range held {
		c := &held[i]
		if c.Debuff || (c.Enh != ESteel && !e.hasHeld) {
			continue
		}
		reps := 1 + mimes
		if c.Seal == SRed {
			reps++
		}
		for r := 0; r < reps; r++ {
			if c.Enh == ESteel {
				mult *= 1.5
			}
			if !e.hasHeld {
				continue
			}
			for k := range js {
				ek := e.eff[k]
				if ek < 0 {
					continue
				}
				switch js[ek].Kind {
				case JBaron:
					if c.Rank == 13 && c.Enh != EStone {
						mult *= 1.5
					}
				case JShootTheMoon:
					if c.Rank == 12 && c.Enh != EStone {
						mult += 13
					}
				case JRaisedFist:
					if i == low {
						mult += 2 * rankChips(c.Rank)
					}
				case JReservedParking:
					if e.isFace(c) {
						if rng == nil {
							earned += e.p(2)
						} else if rng.P(e.p(2)) {
							earned++
							money++
						}
					}
				}
			}
		}
	}

	// ---- Jokers, left to right ----
	chips += e.bgChips
	mult += e.bgMult
	stencils := e.stencils
	spectral := 0
	for i := range js {
		j := &js[i]
		if j.Debuff {
			continue
		}
		switch j.Ed {
		case EdFoil:
			chips += 50
		case EdHolo:
			mult += 10
		}
		if ek := e.eff[i]; ek >= 0 {
			q := &js[ek]
			switch q.Kind {
			case JJoker:
				mult += 4
			case JJolly:
				if has(contains, Pair) {
					mult += 8
				}
			case JZany:
				if has(contains, Trips) {
					mult += 12
				}
			case JMad:
				if has(contains, TwoPair) {
					mult += 10
				}
			case JCrazy:
				if has(contains, Straight) {
					mult += 12
				}
			case JDroll:
				if has(contains, Flush) {
					mult += 10
				}
			case JSly:
				if has(contains, Pair) {
					chips += 50
				}
			case JWily:
				if has(contains, Trips) {
					chips += 100
				}
			case JClever:
				if has(contains, TwoPair) {
					chips += 80
				}
			case JDevious:
				if has(contains, Straight) {
					chips += 100
				}
			case JCrafty:
				if has(contains, Flush) {
					chips += 80
				}
			case JHalf:
				if n <= 3 {
					mult += 20
				}
			case JStencil:
				x := e.slots - nj + stencils
				if x > 1 {
					mult *= float64(x)
				}
			case JCeremonial, JGreenJoker, JRideTheBus, JRedCard, JFlash, JPopcorn, JTrousers:
				mult += q.N
			case JBanner:
				chips += 30 * float64(e.disc)
			case JMysticSummit:
				if e.disc == 0 {
					mult += 15
				}
			case JLoyaltyCard:
				if int(q.N) == 0 {
					mult *= 4
				}
			case JMisprint:
				if rng == nil {
					mult += 11.5
				} else {
					mult += float64(rng.N(24))
				}
			case JSteelJoker:
				mult *= 1 + 0.2*float64(e.steels)
			case JAbstract:
				mult += 3 * float64(nj)
			case JGrosMichel:
				mult += 15
			case JSupernova:
				mult += float64(lvl.Played)
			case JBlackboard:
				ok := true
				for c := range held {
					h := &held[c]
					if !flushSuit(h, Clubs, e.fl.smeared) && !flushSuit(h, Spades, e.fl.smeared) {
						ok = false
						break
					}
				}
				if ok {
					mult *= 3
				}
			case JRunner, JIceCream, JSquare, JCastle, JWee:
				chips += q.N
			case JBlueJoker:
				chips += 2 * float64(e.deckN)
			case JConstellation, JMadness, JVampire, JHologram, JObelisk, JLuckyCat, JRamen, JCampfire, JGlass,
				JHitTheRoad, JCaino, JYorick:
				mult *= q.N
			case JCavendish:
				mult *= 3
			case JCardSharp:
				if lvl.PlayedRound > 1 {
					mult *= 3
				}
			case JErosion:
				if e.short > 0 {
					mult += 4 * float64(e.short)
				}
			case JFortuneTeller:
				mult += float64(e.tarots)
			case JStone:
				chips += 25 * float64(e.stones)
			case JBull:
				if money > 0 {
					chips += 2 * money
				}
			case JAcrobat:
				if e.left == 0 {
					mult *= 3
				}
			case JSwashbuckler:
				for o := range js {
					if o != int(ek) {
						mult += float64(js[o].SellValue())
					}
				}
			case JThrowback:
				mult *= 1 + 0.25*float64(e.skips)
			case JFlowerPot:
				if fourSuits(played, mask, e.fl.smeared) {
					mult *= 3
				}
			case JSeeingDouble:
				club, other := false, false
				for c := 0; c < n; c++ {
					if mask&(1<<c) == 0 || played[c].Debuff || played[c].Enh == EStone {
						continue
					}
					isC := isSuit(&played[c], Clubs, e.fl.smeared)
					isO := isSuit(&played[c], Hearts, e.fl.smeared) || isSuit(&played[c], Spades, e.fl.smeared) ||
						isSuit(&played[c], Diamonds, e.fl.smeared)
					if isC && isO { // a Wild card fills only one side
						if club {
							other = true
						} else {
							club = true
						}
					} else {
						club = club || isC
						other = other || isO
					}
				}
				if club && other {
					mult *= 2
				}
			case JDuo:
				if has(contains, Pair) {
					mult *= 2
				}
			case JTrio:
				if has(contains, Trips) {
					mult *= 3
				}
			case JFamily:
				if has(contains, Quads) {
					mult *= 4
				}
			case JOrder:
				if has(contains, Straight) {
					mult *= 3
				}
			case JTribe:
				if has(contains, Flush) {
					mult *= 2
				}
			case JStuntman:
				chips += 250
			case JDriversLicense:
				if e.enhs >= 16 {
					mult *= 3
				}
			case JBootstraps:
				if money > 0 {
					mult += 2 * math.Floor(money/5)
				}
			case JSuperposition:
				if has(contains, Straight) {
					for c := 0; c < n; c++ {
						if played[c].Rank == 14 && played[c].Enh != EStone {
							tarots++
							break
						}
					}
				}
			case JSeance:
				if has(contains, StraightFlush) {
					spectral++
				}
			case JVagabond:
				if money <= 4 {
					tarots++
				}
			case JMatador:
				if bossTriggered(e.boss, played, ht, e) {
					earned += 8
				}
			case JBaseball:
				// handled below for each Joker
			}
		}
		if e.baseballs > 0 && jokerTable[j.Kind].Rarity == 2 {
			for k := 0; k < e.baseballs; k++ {
				mult *= 1.5
			}
		}
		if j.Ed == EdPoly {
			mult *= 1.5
		}
	}
	for k := uint8(0); k < e.obs[ht]; k++ {
		mult *= 1.5
	}
	if e.plasma {
		t := math.Floor((chips + mult) / 2)
		chips, mult = t, t
	}

	if out != nil {
		out.Chips, out.Mult, out.Money = chips, mult, earned
		out.LevelUp = int(extraLvl)
		if rng == nil {
			out.LevelUp = 0
		}
		out.Spectral = spectral
		out.Tarots = int(tarots + 0.5)
		broken := 0
		for i := 0; i < n; i++ {
			if played[i].Enh == EGlass && mask&(1<<i) != 0 && !played[i].Debuff && rng != nil && rng.P(e.p(4)) {
				out.Broken |= 1 << i
				broken++
			}
		}
		out.Cards = pbuf
		for i := range js {
			j := &js[i]
			if j.Debuff {
				continue
			}
			switch j.Kind {
			case JIceCream:
				j.N -= 5
			case JSelzer:
				j.N--
			case JLoyaltyCard:
				j.N--
				if j.N < 0 {
					j.N = 5
				}
			case JGlass:
				j.N += 0.75 * float64(broken)
			}
		}
		out.Js = append(out.Js, js...)
	}
	return math.Floor(chips * mult)
}

func bossTriggered(b Boss, played []Card, ht HandType, e *Env) bool {
	switch b {
	case BClub, BGoad, BWindow, BHead, BPlant, BPillar, BVerdant:
		for i := range played {
			if played[i].Debuff {
				return true
			}
		}
	case BHook, BTooth:
		return true
	case BArm:
		return e.hands[ht].Level > 1
	case BFlint:
		return true
	case BOx:
		for t := range e.hands {
			if e.hands[t].Played > e.hands[ht].Played {
				return false
			}
		}
		return true
	}
	return false
}

func fourSuits(played []Card, mask uint8, smeared bool) bool {
	var seen [4]bool
	wild := 0
	for i := range played {
		c := &played[i]
		if mask&(1<<i) == 0 || c.Enh == EStone {
			continue
		}
		if c.Enh == EWild && !c.Debuff {
			wild++
			continue
		}
		if c.Debuff {
			continue
		}
		if !smeared {
			seen[c.Suit] = true
			continue
		}
		g := suitGroup(c.Suit)
		if !seen[g] {
			seen[g] = true
		} else {
			seen[g+2] = true
		}
	}
	k := wild
	for _, s := range seen {
		if s {
			k++
		}
	}
	return k >= 4
}
