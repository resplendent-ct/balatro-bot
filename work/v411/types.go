package main

// Core data types: cards, hands, Jokers, consumables, blinds.

type Suit = uint8

const (
	Spades Suit = iota
	Hearts
	Clubs
	Diamonds
)

const suitChars = "SHCD"
const rankChars = "??23456789TJQKA"

type HandType = uint8

const (
	HighCard HandType = iota
	Pair
	TwoPair
	Trips
	Straight
	Flush
	FullHouse
	Quads
	StraightFlush
	FiveKind
	FlushHouse
	FlushFive
	NumHands
)

var handNames = [NumHands]string{"High Card", "Pair", "Two Pair", "Three of a Kind", "Straight", "Flush",
	"Full House", "Four of a Kind", "Straight Flush", "Five of a Kind", "Flush House", "Flush Five"}

type handBase struct{ chips, mult, dc, dm float64 }

var handBases = [NumHands]handBase{
	{5, 1, 10, 1}, {10, 2, 15, 1}, {20, 2, 20, 1}, {30, 3, 20, 2}, {30, 4, 30, 3}, {35, 4, 15, 2},
	{40, 4, 25, 2}, {60, 7, 30, 3}, {100, 8, 40, 4}, {120, 12, 35, 3}, {140, 14, 40, 4}, {160, 16, 50, 3}}

type Enh = uint8

const (
	ENone Enh = iota
	EBonus
	EMult
	EWild
	EGlass
	ESteel
	EStone
	EGold
	ELucky
)

type Edition = uint8

const (
	EdNone Edition = iota
	EdFoil
	EdHolo
	EdPoly
	EdNeg
)

type Seal = uint8

const (
	SNone Seal = iota
	SGold
	SRed
	SBlue
	SPurple
)

// Card is a playing card. Rank runs 2..14 (Ace = 14).
type Card struct {
	ID     int32
	Rank   uint8
	Suit   Suit
	Enh    Enh
	Ed     Edition
	Seal   Seal
	Debuff bool
	Down   bool // face down: its identity is hidden from the player
	Played bool // already played this Ante (The Pillar)
	Forced bool // Cerulean Bell
	Bonus  int16
}

func (c Card) String() string {
	s := string(rankChars[c.Rank]) + string(suitChars[c.Suit])
	if c.Enh == EStone {
		s = "St"
	}
	if c.Enh != ENone {
		s += "*" + []string{"", "bonus", "mult", "wild", "glass", "steel", "stone", "gold", "lucky"}[c.Enh]
	}
	if c.Ed != EdNone {
		s += "+" + editionNames[c.Ed]
	}
	if c.Seal != SNone {
		s += "/" + []string{"", "gold", "red", "blue", "purple"}[c.Seal]
	}
	return s
}

var editionNames = [5]string{"", "foil", "holo", "poly", "negative"}

func rankChips(r uint8) float64 {
	if r == 14 {
		return 11
	}
	if r >= 10 {
		return 10
	}
	return float64(r)
}

// Joker is an owned (or offered) Joker with its running counter.
type Joker struct {
	Kind    JokerKind
	Ed      Edition
	Eternal bool
	Rental  bool
	Debuff  bool
	Perish  int8 // rounds left, 0 = not perishable
	ID      int32
	N       float64 // counter: Mult, Chips, XMult or rounds, by kind
	T       uint8   // target suit / rank / hand type
	T2      uint8   // second target (The Idol's suit)
	Extra   int     // extra sell value
	Cost    int     // price paid / listed
}

func (j Joker) Name() string {
	s := jokerTable[j.Kind].Name
	if j.Ed != EdNone {
		s += " (" + editionNames[j.Ed] + ")"
	}
	return s
}

func (j *Joker) SellValue() int {
	v := j.Cost / 2
	if v < 1 {
		v = 1
	}
	return v + j.Extra
}

type HandInfo struct {
	Level       int
	Played      int
	PlayedRound int
}

func (h HandInfo) base(t HandType) (float64, float64) {
	b := handBases[t]
	l := float64(h.Level - 1)
	return b.chips + b.dc*l, b.mult + b.dm*l
}

// Consumables -------------------------------------------------------------

type CKind = uint8

const (
	CNone CKind = iota
	TFool
	TMagician
	THighPriestess
	TEmpress
	TEmperor
	THierophant
	TLovers
	TChariot
	TJustice
	THermit
	TWheel
	TStrength
	THangedMan
	TDeath
	TTemperance
	TDevil
	TTower
	TStar
	TMoon
	TSun
	TJudgement
	TWorld
	PMercury
	PVenus
	PEarth
	PMars
	PJupiter
	PSaturn
	PUranus
	PNeptune
	PPluto
	PPlanetX
	PCeres
	PEris
	XFamiliar
	XGrim
	XIncantation
	XTalisman
	XAura
	XWraith
	XSigil
	XOuija
	XEctoplasm
	XImmolate
	XAnkh
	XDejaVu
	XHex
	XTrance
	XMedium
	XCryptid
	XSoul
	XBlackHole
	NumC
)

var cKeys = [NumC]string{"", "c_fool", "c_magician", "c_high_priestess", "c_empress", "c_emperor", "c_heirophant",
	"c_lovers", "c_chariot", "c_justice", "c_hermit", "c_wheel_of_fortune", "c_strength", "c_hanged_man", "c_death",
	"c_temperance", "c_devil", "c_tower", "c_star", "c_moon", "c_sun", "c_judgement", "c_world",
	"c_mercury", "c_venus", "c_earth", "c_mars", "c_jupiter", "c_saturn", "c_uranus", "c_neptune", "c_pluto",
	"c_planet_x", "c_ceres", "c_eris",
	"c_familiar", "c_grim", "c_incantation", "c_talisman", "c_aura", "c_wraith", "c_sigil", "c_ouija", "c_ectoplasm",
	"c_immolate", "c_ankh", "c_deja_vu", "c_hex", "c_trance", "c_medium", "c_cryptid", "c_soul", "c_black_hole"}

func isTarot(c CKind) bool    { return c >= TFool && c <= TWorld }
func isPlanet(c CKind) bool   { return c >= PMercury && c <= PEris }
func isSpectral(c CKind) bool { return c >= XFamiliar && c <= XBlackHole }

var planetHand = map[CKind]HandType{PMercury: Pair, PVenus: Trips, PEarth: FullHouse, PMars: Quads, PJupiter: Flush,
	PSaturn: Straight, PUranus: TwoPair, PNeptune: StraightFlush, PPluto: HighCard, PPlanetX: FiveKind,
	PCeres: FlushHouse, PEris: FlushFive}

var handPlanet = func() (a [NumHands]CKind) {
	for k, v := range planetHand {
		a[v] = k
	}
	return
}()

// how many hand cards each targeted consumable takes: {min, max}
var cTargets = map[CKind][2]int{TMagician: {1, 2}, TEmpress: {1, 2}, THierophant: {1, 2}, TLovers: {1, 1},
	TChariot: {1, 1}, TJustice: {1, 1}, TStrength: {1, 2}, THangedMan: {1, 2}, TDeath: {2, 2}, TDevil: {1, 1},
	TTower: {1, 1}, TStar: {1, 3}, TMoon: {1, 3}, TSun: {1, 3}, TWorld: {1, 3}, XTalisman: {1, 1}, XAura: {1, 1},
	XDejaVu: {1, 1}, XTrance: {1, 1}, XMedium: {1, 1}, XCryptid: {1, 1}}

func needsHand(c CKind) bool {
	if _, ok := cTargets[c]; ok {
		return true
	}
	switch c {
	case XFamiliar, XGrim, XIncantation, XSigil, XOuija, XImmolate:
		return true
	}
	return false
}

type Consumable struct {
	Kind  CKind
	Neg   bool
	ID    int32
	Cost  int
	Extra int
}

// Vouchers ----------------------------------------------------------------

type Voucher = uint8

const (
	VNone Voucher = iota
	VOverstock
	VOverstockPlus
	VClearance
	VLiquidation
	VHone
	VGlowUp
	VRerollSurplus
	VRerollGlut
	VCrystalBall
	VOmenGlobe
	VTelescope
	VObservatory
	VGrabber
	VNachoTong
	VWasteful
	VRecyclomancy
	VTarotMerchant
	VTarotTycoon
	VPlanetMerchant
	VPlanetTycoon
	VSeedMoney
	VMoneyTree
	VBlank
	VAntimatter
	VMagicTrick
	VIllusion
	VHieroglyph
	VPetroglyph
	VDirectorsCut
	VRetcon
	VPaintBrush
	VPalette
	NumV
)

var vKeys = [NumV]string{"", "v_overstock_norm", "v_overstock_plus", "v_clearance_sale", "v_liquidation", "v_hone",
	"v_glow_up", "v_reroll_surplus", "v_reroll_glut", "v_crystal_ball", "v_omen_globe", "v_telescope", "v_observatory",
	"v_grabber", "v_nacho_tong", "v_wasteful", "v_recyclomancy", "v_tarot_merchant", "v_tarot_tycoon",
	"v_planet_merchant", "v_planet_tycoon", "v_seed_money", "v_money_tree", "v_blank", "v_antimatter", "v_magic_trick",
	"v_illusion", "v_hieroglyph", "v_petroglyph", "v_directors_cut", "v_retcon", "v_paint_brush", "v_palette"}

// Packs -------------------------------------------------------------------

type PackKind = uint8

const (
	PkArcana PackKind = iota
	PkCelestial
	PkStandard
	PkBuffoon
	PkSpectral
)

type Pack struct {
	Kind PackKind
	Size uint8 // 0 normal, 1 jumbo, 2 mega
	Cost int
	Sold bool
}

var packNames = [5]string{"arcana", "celestial", "standard", "buffoon", "spectral"}
var sizeNames = [3]string{"normal", "jumbo", "mega"}

func (p Pack) String() string { return sizeNames[p.Size] + " " + packNames[p.Kind] }

func (p Pack) shown() int {
	n := 3
	if p.Kind == PkBuffoon || p.Kind == PkSpectral {
		n = 2
	}
	if p.Size > 0 {
		n += 2
	}
	return n
}
func (p Pack) picks() int {
	if p.Size == 2 {
		return 2
	}
	return 1
}

// Blinds ------------------------------------------------------------------

type Boss = uint8

const (
	BNone Boss = iota
	BHook
	BOx
	BHouse
	BWall
	BWheel
	BArm
	BClub
	BFish
	BPsychic
	BGoad
	BWater
	BWindow
	BManacle
	BEye
	BMouth
	BPlant
	BSerpent
	BPillar
	BNeedle
	BHead
	BTooth
	BFlint
	BMark
	BAmber
	BVerdant
	BViolet
	BCrimson
	BCerulean
	NumBoss
)

type bossInfo struct {
	Name string
	Min  int
	Mult float64
}

var bosses = [NumBoss]bossInfo{{"", 0, 0}, {"The Hook", 1, 2}, {"The Ox", 6, 2}, {"The House", 2, 2}, {"The Wall", 2, 4},
	{"The Wheel", 2, 2}, {"The Arm", 2, 2}, {"The Club", 1, 2}, {"The Fish", 2, 2}, {"The Psychic", 1, 2},
	{"The Goad", 1, 2}, {"The Water", 2, 2}, {"The Window", 1, 2}, {"The Manacle", 1, 2}, {"The Eye", 3, 2},
	{"The Mouth", 2, 2}, {"The Plant", 4, 2}, {"The Serpent", 5, 2}, {"The Pillar", 1, 2}, {"The Needle", 2, 1},
	{"The Head", 1, 2}, {"The Tooth", 3, 2}, {"The Flint", 2, 2}, {"The Mark", 2, 2},
	{"Amber Acorn", 8, 2}, {"Verdant Leaf", 8, 2}, {"Violet Vessel", 8, 6}, {"Crimson Heart", 8, 2}, {"Cerulean Bell", 8, 2}}

// Tags --------------------------------------------------------------------

type Tag = uint8

const (
	TagNone Tag = iota
	TagUncommon
	TagRare
	TagNegative
	TagFoil
	TagHolo
	TagPoly
	TagInvestment
	TagVoucher
	TagBoss
	TagStandard
	TagCharm
	TagMeteor
	TagBuffoon
	TagHandy
	TagGarbage
	TagEthereal
	TagCoupon
	TagDouble
	TagJuggle
	TagD6
	TagTopup
	TagSpeed
	TagOrbital
	TagEconomy
	NumTag
)

var tagNames = [NumTag]string{"", "Uncommon Tag", "Rare Tag", "Negative Tag", "Foil Tag", "Holographic Tag",
	"Polychrome Tag", "Investment Tag", "Voucher Tag", "Boss Tag", "Standard Tag", "Charm Tag", "Meteor Tag",
	"Buffoon Tag", "Handy Tag", "Garbage Tag", "Ethereal Tag", "Coupon Tag", "Double Tag", "Juggle Tag", "D6 Tag",
	"Top-up Tag", "Speed Tag", "Orbital Tag", "Economy Tag"}

func tagMinAnte(t Tag) int {
	switch t {
	case TagNegative, TagStandard, TagMeteor, TagBuffoon, TagHandy, TagGarbage, TagEthereal, TagTopup, TagOrbital:
		return 2
	}
	return 1
}

// Decks and stakes --------------------------------------------------------

type Deck = uint8

const (
	DRed Deck = iota
	DBlue
	DYellow
	DGreen
	DBlack
	DMagic
	DNebula
	DGhost
	DAbandoned
	DCheckered
	DZodiac
	DPainted
	DAnaglyph
	DPlasma
	DErratic
	NumDeck
)

var deckNames = [NumDeck]string{"RED", "BLUE", "YELLOW", "GREEN", "BLACK", "MAGIC", "NEBULA", "GHOST", "ABANDONED",
	"CHECKERED", "ZODIAC", "PAINTED", "ANAGLYPH", "PLASMA", "ERRATIC"}
var stakeNames = [8]string{"WHITE", "RED", "GREEN", "BLACK", "BLUE", "PURPLE", "ORANGE", "GOLD"}

// RNG ---------------------------------------------------------------------

// RNG is a small, fast generator (xorshift64*). It is not the game's own generator.
type RNG struct{ s uint64 }

func NewRNG(seed uint64) *RNG {
	r := &RNG{seed*0x9E3779B97F4A7C15 + 0x1234567}
	if r.s == 0 {
		r.s = 88172645463325252
	}
	for i := 0; i < 4; i++ {
		r.U64()
	}
	return r
}
func (r *RNG) U64() uint64 {
	r.s ^= r.s >> 12
	r.s ^= r.s << 25
	r.s ^= r.s >> 27
	return r.s * 0x2545F4914F6CDD1D
}
func (r *RNG) F() float64       { return float64(r.U64()>>11) / (1 << 53) }
func (r *RNG) N(n int) int      { return int((r.U64() >> 32) * uint64(n) >> 32) }
func (r *RNG) P(p float64) bool { return r.F() < p }
