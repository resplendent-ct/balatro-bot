package main

// Joker table: key, name, price, rarity (1 common .. 4 legendary) and copy/sticker flags.

type JokerKind = uint8

const (
	JNone JokerKind = iota
	JJoker
	JGreedyJoker
	JLustyJoker
	JWrathfulJoker
	JGluttenousJoker
	JJolly
	JZany
	JMad
	JCrazy
	JDroll
	JSly
	JWily
	JClever
	JDevious
	JCrafty
	JHalf
	JStencil
	JFourFingers
	JMime
	JCreditCard
	JCeremonial
	JBanner
	JMysticSummit
	JMarble
	JLoyaltyCard
	J8Ball
	JMisprint
	JDusk
	JRaisedFist
	JChaos
	JFibonacci
	JSteelJoker
	JScaryFace
	JAbstract
	JDelayedGrat
	JHack
	JPareidolia
	JGrosMichel
	JEvenSteven
	JOddTodd
	JScholar
	JBusiness
	JSupernova
	JRideTheBus
	JSpace
	JEgg
	JBurglar
	JBlackboard
	JRunner
	JIceCream
	JDna
	JSplash
	JBlueJoker
	JSixthSense
	JConstellation
	JHiker
	JFaceless
	JGreenJoker
	JSuperposition
	JTodoList
	JCavendish
	JCardSharp
	JRedCard
	JMadness
	JSquare
	JSeance
	JRiffRaff
	JVampire
	JShortcut
	JHologram
	JVagabond
	JBaron
	JCloud9
	JRocket
	JObelisk
	JMidasMask
	JLuchador
	JPhotograph
	JGift
	JTurtleBean
	JErosion
	JReservedParking
	JMail
	JToTheMoon
	JHallucination
	JFortuneTeller
	JJuggler
	JDrunkard
	JStone
	JGolden
	JLuckyCat
	JBaseball
	JBull
	JDietCola
	JTrading
	JFlash
	JPopcorn
	JTrousers
	JAncient
	JRamen
	JWalkieTalkie
	JSelzer
	JCastle
	JSmiley
	JCampfire
	JTicket
	JMrBones
	JAcrobat
	JSockAndBuskin
	JSwashbuckler
	JTroubadour
	JCertificate
	JSmeared
	JThrowback
	JHangingChad
	JRoughGem
	JBloodstone
	JArrowhead
	JOnyxAgate
	JGlass
	JRingMaster
	JFlowerPot
	JBlueprint
	JWee
	JMerryAndy
	JOops
	JIdol
	JSeeingDouble
	JMatador
	JHitTheRoad
	JDuo
	JTrio
	JFamily
	JOrder
	JTribe
	JStuntman
	JInvisible
	JBrainstorm
	JSatellite
	JShootTheMoon
	JDriversLicense
	JCartomancer
	JAstronomer
	JBurnt
	JBootstraps
	JCaino
	JTriboulet
	JYorick
	JChicot
	JPerkeo
	NumJ
)

type jokerInfo struct {
	Key, Name                         string
	Cost, Rarity                      int
	NoCopy, NoEternal, NoPerish, Cond bool
}

var jokerTable = [NumJ]jokerInfo{{},
	{"j_joker", "Joker", 2, 1, false, false, false, false},
	{"j_greedy_joker", "Greedy Joker", 5, 1, false, false, false, false},
	{"j_lusty_joker", "Lusty Joker", 5, 1, false, false, false, false},
	{"j_wrathful_joker", "Wrathful Joker", 5, 1, false, false, false, false},
	{"j_gluttenous_joker", "Gluttonous Joker", 5, 1, false, false, false, false},
	{"j_jolly", "Jolly Joker", 3, 1, false, false, false, false},
	{"j_zany", "Zany Joker", 4, 1, false, false, false, false},
	{"j_mad", "Mad Joker", 4, 1, false, false, false, false},
	{"j_crazy", "Crazy Joker", 4, 1, false, false, false, false},
	{"j_droll", "Droll Joker", 4, 1, false, false, false, false},
	{"j_sly", "Sly Joker", 3, 1, false, false, false, false},
	{"j_wily", "Wily Joker", 4, 1, false, false, false, false},
	{"j_clever", "Clever Joker", 4, 1, false, false, false, false},
	{"j_devious", "Devious Joker", 4, 1, false, false, false, false},
	{"j_crafty", "Crafty Joker", 4, 1, false, false, false, false},
	{"j_half", "Half Joker", 5, 1, false, false, false, false},
	{"j_stencil", "Joker Stencil", 8, 2, false, false, false, false},
	{"j_four_fingers", "Four Fingers", 7, 2, true, false, false, false},
	{"j_mime", "Mime", 5, 2, false, false, false, false},
	{"j_credit_card", "Credit Card", 1, 1, true, false, false, false},
	{"j_ceremonial", "Ceremonial Dagger", 6, 2, false, false, true, false},
	{"j_banner", "Banner", 5, 1, false, false, false, false},
	{"j_mystic_summit", "Mystic Summit", 5, 1, false, false, false, false},
	{"j_marble", "Marble Joker", 6, 2, false, false, false, false},
	{"j_loyalty_card", "Loyalty Card", 5, 2, false, false, false, false},
	{"j_8_ball", "8 Ball", 5, 1, false, false, false, false},
	{"j_misprint", "Misprint", 4, 1, false, false, false, false},
	{"j_dusk", "Dusk", 5, 2, false, false, false, false},
	{"j_raised_fist", "Raised Fist", 5, 1, false, false, false, false},
	{"j_chaos", "Chaos the Clown", 4, 1, true, false, false, false},
	{"j_fibonacci", "Fibonacci", 8, 2, false, false, false, false},
	{"j_steel_joker", "Steel Joker", 7, 2, false, false, false, true},
	{"j_scary_face", "Scary Face", 4, 1, false, false, false, false},
	{"j_abstract", "Abstract Joker", 4, 1, false, false, false, false},
	{"j_delayed_grat", "Delayed Gratification", 4, 1, true, false, false, false},
	{"j_hack", "Hack", 6, 2, false, false, false, false},
	{"j_pareidolia", "Pareidolia", 5, 2, true, false, false, false},
	{"j_gros_michel", "Gros Michel", 5, 1, false, true, false, true},
	{"j_even_steven", "Even Steven", 4, 1, false, false, false, false},
	{"j_odd_todd", "Odd Todd", 4, 1, false, false, false, false},
	{"j_scholar", "Scholar", 4, 1, false, false, false, false},
	{"j_business", "Business Card", 4, 1, false, false, false, false},
	{"j_supernova", "Supernova", 5, 1, false, false, false, false},
	{"j_ride_the_bus", "Ride the Bus", 6, 1, false, false, true, false},
	{"j_space", "Space Joker", 5, 2, false, false, false, false},
	{"j_egg", "Egg", 4, 1, true, false, false, false},
	{"j_burglar", "Burglar", 6, 2, false, false, false, false},
	{"j_blackboard", "Blackboard", 6, 2, false, false, false, false},
	{"j_runner", "Runner", 5, 1, false, false, true, false},
	{"j_ice_cream", "Ice Cream", 5, 1, false, true, false, false},
	{"j_dna", "DNA", 8, 3, false, false, false, false},
	{"j_splash", "Splash", 3, 1, true, false, false, false},
	{"j_blue_joker", "Blue Joker", 5, 1, false, false, false, false},
	{"j_sixth_sense", "Sixth Sense", 6, 2, true, false, false, false},
	{"j_constellation", "Constellation", 6, 2, false, false, true, false},
	{"j_hiker", "Hiker", 5, 2, false, false, false, false},
	{"j_faceless", "Faceless Joker", 4, 1, false, false, false, false},
	{"j_green_joker", "Green Joker", 4, 1, false, false, true, false},
	{"j_superposition", "Superposition", 4, 1, false, false, false, false},
	{"j_todo_list", "To Do List", 4, 1, false, false, false, false},
	{"j_cavendish", "Cavendish", 4, 1, false, true, false, true},
	{"j_card_sharp", "Card Sharp", 6, 2, false, false, false, false},
	{"j_red_card", "Red Card", 5, 1, false, false, true, false},
	{"j_madness", "Madness", 7, 2, false, false, true, false},
	{"j_square", "Square Joker", 4, 1, false, false, true, false},
	{"j_seance", "Seance", 6, 2, false, false, false, false},
	{"j_riff_raff", "Riff-Raff", 6, 1, false, false, false, false},
	{"j_vampire", "Vampire", 7, 2, false, false, true, false},
	{"j_shortcut", "Shortcut", 7, 2, true, false, false, false},
	{"j_hologram", "Hologram", 7, 2, false, false, true, false},
	{"j_vagabond", "Vagabond", 8, 3, false, false, false, false},
	{"j_baron", "Baron", 8, 3, false, false, false, false},
	{"j_cloud_9", "Cloud 9", 7, 2, true, false, false, false},
	{"j_rocket", "Rocket", 6, 2, true, false, true, false},
	{"j_obelisk", "Obelisk", 8, 3, false, false, true, false},
	{"j_midas_mask", "Midas Mask", 7, 2, true, false, false, false},
	{"j_luchador", "Luchador", 5, 2, false, true, false, false},
	{"j_photograph", "Photograph", 5, 1, false, false, false, false},
	{"j_gift", "Gift Card", 6, 2, true, false, false, false},
	{"j_turtle_bean", "Turtle Bean", 6, 2, true, true, false, false},
	{"j_erosion", "Erosion", 6, 2, false, false, false, false},
	{"j_reserved_parking", "Reserved Parking", 6, 1, false, false, false, false},
	{"j_mail", "Mail-In Rebate", 4, 1, false, false, false, false},
	{"j_to_the_moon", "To the Moon", 5, 2, true, false, false, false},
	{"j_hallucination", "Hallucination", 4, 1, false, false, false, false},
	{"j_fortune_teller", "Fortune Teller", 6, 1, false, false, false, false},
	{"j_juggler", "Juggler", 4, 1, true, false, false, false},
	{"j_drunkard", "Drunkard", 4, 1, true, false, false, false},
	{"j_stone", "Stone Joker", 6, 2, false, false, false, true},
	{"j_golden", "Golden Joker", 6, 1, true, false, false, false},
	{"j_lucky_cat", "Lucky Cat", 6, 2, false, false, true, true},
	{"j_baseball", "Baseball Card", 8, 3, false, false, false, false},
	{"j_bull", "Bull", 6, 2, false, false, false, false},
	{"j_diet_cola", "Diet Cola", 6, 2, false, true, false, false},
	{"j_trading", "Trading Card", 6, 2, true, false, false, false},
	{"j_flash", "Flash Card", 5, 2, false, false, true, false},
	{"j_popcorn", "Popcorn", 5, 1, false, true, false, false},
	{"j_trousers", "Spare Trousers", 6, 2, false, false, true, false},
	{"j_ancient", "Ancient Joker", 8, 3, false, false, false, false},
	{"j_ramen", "Ramen", 6, 2, false, true, false, false},
	{"j_walkie_talkie", "Walkie Talkie", 4, 1, false, false, false, false},
	{"j_selzer", "Seltzer", 6, 2, false, true, false, false},
	{"j_castle", "Castle", 6, 2, false, false, true, false},
	{"j_smiley", "Smiley Face", 4, 1, false, false, false, false},
	{"j_campfire", "Campfire", 9, 3, false, false, false, false},
	{"j_ticket", "Golden Ticket", 5, 1, false, false, false, true},
	{"j_mr_bones", "Mr. Bones", 5, 2, true, true, false, false},
	{"j_acrobat", "Acrobat", 6, 2, false, false, false, false},
	{"j_sock_and_buskin", "Sock and Buskin", 6, 2, false, false, false, false},
	{"j_swashbuckler", "Swashbuckler", 4, 1, false, false, false, false},
	{"j_troubadour", "Troubadour", 6, 2, true, false, false, false},
	{"j_certificate", "Certificate", 6, 2, false, false, false, false},
	{"j_smeared", "Smeared Joker", 7, 2, true, false, false, false},
	{"j_throwback", "Throwback", 6, 2, false, false, false, false},
	{"j_hanging_chad", "Hanging Chad", 4, 1, false, false, false, false},
	{"j_rough_gem", "Rough Gem", 7, 2, false, false, false, false},
	{"j_bloodstone", "Bloodstone", 7, 2, false, false, false, false},
	{"j_arrowhead", "Arrowhead", 7, 2, false, false, false, false},
	{"j_onyx_agate", "Onyx Agate", 7, 2, false, false, false, false},
	{"j_glass", "Glass Joker", 6, 2, false, false, true, true},
	{"j_ring_master", "Showman", 5, 2, true, false, false, false},
	{"j_flower_pot", "Flower Pot", 6, 2, false, false, false, false},
	{"j_blueprint", "Blueprint", 10, 3, false, false, false, false},
	{"j_wee", "Wee Joker", 8, 3, false, false, true, false},
	{"j_merry_andy", "Merry Andy", 7, 2, true, false, false, false},
	{"j_oops", "Oops! All 6s", 4, 2, true, false, false, false},
	{"j_idol", "The Idol", 6, 2, false, false, false, false},
	{"j_seeing_double", "Seeing Double", 6, 2, false, false, false, false},
	{"j_matador", "Matador", 7, 2, false, false, false, false},
	{"j_hit_the_road", "Hit the Road", 8, 3, false, false, false, false},
	{"j_duo", "The Duo", 8, 3, false, false, false, false},
	{"j_trio", "The Trio", 8, 3, false, false, false, false},
	{"j_family", "The Family", 8, 3, false, false, false, false},
	{"j_order", "The Order", 8, 3, false, false, false, false},
	{"j_tribe", "The Tribe", 8, 3, false, false, false, false},
	{"j_stuntman", "Stuntman", 7, 3, false, false, false, false},
	{"j_invisible", "Invisible Joker", 8, 3, true, true, false, false},
	{"j_brainstorm", "Brainstorm", 10, 3, false, false, false, false},
	{"j_satellite", "Satellite", 6, 2, true, false, false, false},
	{"j_shoot_the_moon", "Shoot the Moon", 5, 1, false, false, false, false},
	{"j_drivers_license", "Driver's License", 7, 3, false, false, false, false},
	{"j_cartomancer", "Cartomancer", 6, 2, false, false, false, false},
	{"j_astronomer", "Astronomer", 8, 2, true, false, false, false},
	{"j_burnt", "Burnt Joker", 8, 3, false, false, false, false},
	{"j_bootstraps", "Bootstraps", 7, 2, false, false, false, false},
	{"j_caino", "Canio", 20, 4, false, false, false, false},
	{"j_triboulet", "Triboulet", 20, 4, false, false, false, false},
	{"j_yorick", "Yorick", 20, 4, false, false, false, false},
	{"j_chicot", "Chicot", 20, 4, true, false, false, false},
	{"j_perkeo", "Perkeo", 20, 4, false, false, false, false},
}

var jokerByKey = func() map[string]JokerKind {
	m := map[string]JokerKind{}
	for i := JokerKind(1); i < NumJ; i++ {
		m[jokerTable[i].Key] = i
	}
	return m
}()
