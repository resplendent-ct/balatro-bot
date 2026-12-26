package main

import "math"

type Phase = uint8

const (
	PhBlind Phase = iota // choosing to play or skip a blind
	PhHand               // cards are dealt, playing or discarding
	PhCash               // round won, waiting to cash out
	PhShop
	PhPack
	PhOver
)

type ItemKind = uint8

const (
	ItJoker ItemKind = iota
	ItCons
	ItCard
)

// Item is one card on sale or in an open pack.
type Item struct {
	Kind  ItemKind
	Joker Joker
	Cons  CKind
	Card  Card
	Cost  int
}

// State is everything a player can see (plus the run's bookkeeping). The draw pile is stored as an
// unordered set: the simulator draws at random from it, so no draw order exists to be peeked at.
type State struct {
	Deck    Deck
	Stake   int
	Phase   Phase
	Ante    int
	Round   int
	Blind   int // 0 small, 1 big, 2 boss
	Boss    Boss
	BossOff bool   // boss ability disabled
	Tags    [2]Tag // skip rewards for the small and big blind
	Won     bool
	Endless bool

	Money    int
	Hand     []Card
	Draw     []Card
	Gone     []Card // played or discarded this round
	Jokers   []Joker
	JHidden  bool // Amber Acorn: Jokers are face down
	Cons     []Consumable
	Slots    int
	CSlots   int
	Vouchers [NumV]bool
	Hands    [NumHands]HandInfo

	HandsMax, DiscMax, HandSize int
	HandsLeft, DiscLeft         int
	PlayedRound, DiscUsed       int
	HandSizeRound               int // temporary change this round
	Chips, Need                 float64
	Mouth                       int8

	PlayedRun  int
	UnusedDisc int
	Skips      int
	Tarots     int
	PlanetSeen uint16
	StartDeck  int
	LastTP     CKind
	GrosGone   bool

	// per-round targets
	IdolR, MailR             uint8
	IdolS, AncientS, CastleS Suit

	// shop
	Shop       []Item
	ShopV      []Voucher
	Packs      []Pack
	RerollCost int
	Rerolls    int
	FreeRolls  int
	BossRolls  int

	// open pack
	Pack      Pack
	PackItems []Item
	PackPicks int
	PackBack  Phase

	Pending []Tag // tags waiting for their moment

	measured float64 // evaluation switch, see Params.Measured
}

func (s *State) hasJ(k JokerKind) bool {
	for i := range s.Jokers {
		if s.Jokers[i].Kind == k && !s.Jokers[i].Debuff {
			return true
		}
	}
	return false
}

func (s *State) countJ(k JokerKind) int {
	n := 0
	for i := range s.Jokers {
		if s.Jokers[i].Kind == k && !s.Jokers[i].Debuff {
			n++
		}
	}
	return n
}

func (s *State) boss() Boss {
	if s.Blind != 2 || s.BossOff || s.hasJ(JChicot) {
		return BNone
	}
	return s.Boss
}

func (s *State) fullDeck() []Card {
	d := make([]Card, 0, len(s.Hand)+len(s.Draw)+len(s.Gone))
	d = append(d, s.Hand...)
	d = append(d, s.Draw...)
	return append(d, s.Gone...)
}

func (s *State) usedJ() int { // Negative Jokers bring their own slot
	n := 0
	for i := range s.Jokers {
		if s.Jokers[i].Ed != EdNeg {
			n++
		}
	}
	return n
}
func (s *State) usedC() int {
	n := 0
	for i := range s.Cons {
		if !s.Cons[i].Neg {
			n++
		}
	}
	return n
}

// slots as the game counts them for Joker Stencil: base slots plus one per Negative Joker
func (s *State) slotTotal() int { return s.Slots + len(s.Jokers) - s.usedJ() }

func (s *State) interestCap() int {
	switch {
	case s.Vouchers[VMoneyTree]:
		return 20
	case s.Vouchers[VSeedMoney]:
		return 10
	}
	return 5
}

func (s *State) discount() int {
	switch {
	case s.Vouchers[VLiquidation]:
		return 50
	case s.Vouchers[VClearance]:
		return 25
	}
	return 0
}

func (s *State) price(base int, ed Edition) int {
	add := [5]int{0, 2, 3, 5, 5}[ed]
	c := int(math.Floor((float64(base+add) + 0.5) * float64(100-s.discount()) / 100))
	if c < 1 {
		c = 1
	}
	return c
}

var anteBase = [3][8]float64{
	{300, 800, 2000, 5000, 11000, 20000, 35000, 50000},
	{300, 900, 2600, 8000, 20000, 36000, 60000, 100000},
	{300, 1000, 3200, 9000, 25000, 60000, 110000, 200000}}

func anteChips(ante, stake int) float64 {
	t := 0
	if stake >= 5 {
		t = 2
	} else if stake >= 2 {
		t = 1
	}
	if ante < 1 {
		return 100
	}
	if ante <= 8 {
		return anteBase[t][ante-1]
	}
	a, b, c := anteBase[t][7], 1.6, float64(ante-8)
	d := 1 + 0.2*c
	v := math.Floor(a * math.Pow(b+math.Pow(0.75*c, d), c))
	m := math.Pow(10, math.Floor(math.Log10(v))-1)
	return v - math.Mod(v, m)
}

// needFor is the score to beat for a blind (0 small, 1 big, 2 boss) at an ante.
func (s *State) needFor(ante, blind int, boss Boss) float64 {
	m := 1.0
	switch blind {
	case 1:
		m = 1.5
	case 2:
		m = 2
		if boss != BNone {
			m = bosses[boss].Mult
		}
		if s.hasJ(JChicot) && (boss == BWall || boss == BViolet) {
			m = 2
		}
	}
	if s.Deck == DPlasma {
		m *= 2
	}
	return anteChips(ante, s.Stake) * m
}

func (s *State) blindReward(blind int, boss Boss) int {
	switch {
	case blind == 0 && s.Stake >= 1:
		return 0
	case blind == 0:
		return 3
	case blind == 1:
		return 4
	case boss >= BAmber:
		return 8
	}
	return 5
}

// NewEnv prepares scoring for the current state. handsAfter and disc are the hands and discards
// that will remain once the hand being scored has been played.
func (s *State) NewEnv(handsAfter, disc int) *Env {
	e := &Env{hands: s.Hands, money: s.Money, left: handsAfter, disc: disc, played: s.PlayedRun,
		deckN: len(s.Draw), tarots: s.Tarots, skips: s.Skips, slots: s.slotTotal(), boss: s.boss(),
		plasma: s.Deck == DPlasma, mouth: s.Mouth, first: s.PlayedRound == 0}
	total := 0
	for _, pile := range [3][]Card{s.Hand, s.Draw, s.Gone} {
		total += len(pile)
		for i := range pile {
			switch pile[i].Enh {
			case ENone:
				continue
			case ESteel:
				e.steels++
			case EStone:
				e.stones++
			}
			e.enhs++
		}
	}
	e.short = s.StartDeck - total
	if s.Vouchers[VObservatory] {
		for _, c := range s.Cons {
			if isPlanet(c.Kind) {
				e.obs[planetHand[c.Kind]]++
			}
		}
	}
	e.setJokers(s.Jokers)
	return e
}

func (s *State) syncTargets() { // round-wide targets shown on the Jokers
	for i := range s.Jokers {
		j := &s.Jokers[i]
		switch j.Kind {
		case JIdol:
			j.T, j.T2 = s.IdolR, s.IdolS
		case JAncient:
			j.T = s.AncientS
		case JCastle:
			j.T = s.CastleS
		case JMail:
			j.T = s.MailR
		}
	}
}

func (s *State) clone() *State {
	t := *s
	t.Hand = append([]Card(nil), s.Hand...)
	t.Draw = append([]Card(nil), s.Draw...)
	t.Gone = append([]Card(nil), s.Gone...)
	t.Jokers = append([]Joker(nil), s.Jokers...)
	t.Cons = append([]Consumable(nil), s.Cons...)
	t.Shop = append([]Item(nil), s.Shop...)
	t.ShopV = append([]Voucher(nil), s.ShopV...)
	t.Packs = append([]Pack(nil), s.Packs...)
	t.PackItems = append([]Item(nil), s.PackItems...)
	t.Pending = append([]Tag(nil), s.Pending...)
	return &t
}

// newJoker sets a Joker's starting counter.
func newJoker(k JokerKind) Joker {
	j := Joker{Kind: k, Cost: jokerTable[k].Cost}
	switch k {
	case JIceCream:
		j.N = 100
	case JPopcorn:
		j.N = 20
	case JRamen:
		j.N = 2
	case JSelzer:
		j.N = 10
	case JTurtleBean:
		j.N = 5
	case JLoyaltyCard:
		j.N = 5
	case JRocket:
		j.N = 1
	case JConstellation, JMadness, JVampire, JHologram, JObelisk, JLuckyCat, JCampfire, JGlass, JHitTheRoad, JCaino,
		JYorick:
		j.N = 1
	}
	return j
}

// handSizeOf is the change in hand size a Joker gives.
func handSizeOf(j *Joker) int {
	if j.Debuff {
		return 0
	}
	switch j.Kind {
	case JJuggler:
		return 1
	case JTroubadour:
		return 2
	case JMerryAndy:
		return -1
	case JStuntman:
		return -2
	case JTurtleBean:
		return int(j.N)
	}
	return 0
}
func handsOf(j *Joker) int {
	if !j.Debuff && j.Kind == JTroubadour {
		return -1
	}
	return 0
}
func discOf(j *Joker) int {
	if j.Debuff {
		return 0
	}
	switch j.Kind {
	case JDrunkard:
		return 1
	case JMerryAndy:
		return 3
	}
	return 0
}

// effective limits: base values (HandSize, HandsMax, DiscMax) already include vouchers and decks,
// Joker effects are added here.
func (s *State) curHandSize() int {
	n := s.HandSize + s.HandSizeRound
	for i := range s.Jokers {
		n += handSizeOf(&s.Jokers[i])
	}
	if s.Phase == PhHand && s.boss() == BManacle {
		n--
	}
	if n < 0 {
		n = 0
	}
	return n
}
func (s *State) roundHands() int {
	n := s.HandsMax
	for i := range s.Jokers {
		n += handsOf(&s.Jokers[i])
	}
	if n < 1 {
		n = 1
	}
	return n
}
func (s *State) roundDisc() int {
	n := s.DiscMax
	for i := range s.Jokers {
		n += discOf(&s.Jokers[i])
	}
	if n < 0 {
		n = 0
	}
	return n
}

type ActKind uint8

const (
	ASelect ActKind = iota
	ASkipBlind
	APlay
	ADiscard
	ACashOut
	ABuy
	ABuyVoucher
	ABuyPack
	AReroll
	ASellJoker
	ASellCons
	AUse
	APick
	ASkipPack
	ANextRound
	AOrder
	ABossReroll
)

var actNames = [...]string{"select blind", "skip blind", "play", "discard", "cash out", "buy", "buy voucher", "buy pack",
	"reroll", "sell joker", "sell consumable", "use", "pick", "skip pack", "next round", "order jokers", "reroll boss"}

// Action is one decision. Idx is the item, Cards are hand positions (or a Joker order for AOrder).
type Action struct {
	Kind  ActKind
	Idx   int
	Cards []int
	Why   string
}

// Bot chooses the next action from what a player can see.
type Bot interface {
	Act(s *State) Action
	Name() string
}
