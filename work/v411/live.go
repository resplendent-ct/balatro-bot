package main

// The connection to the real game, through the BalatroBot mod's JSON-RPC interface.

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type rpcError struct {
	Name, Message string
	Code          int
}

func (e *rpcError) Error() string { return e.Name + ": " + e.Message }

type client struct {
	url string
	hc  http.Client
	id  int
}

func (c *client) call(method string, params map[string]any) (any, error) {
	c.id++
	if params == nil {
		params = map[string]any{}
	}
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": method, "params": params, "id": c.id})
	resp, err := c.hc.Post(c.url, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusConflict {
		return nil, errAnotherRun
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("game connection: %s", resp.Status)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("reply was not JSON: %v", err)
	}
	if v["id"] != nil && num(v["id"]) != c.id {
		return nil, fmt.Errorf("stale response for %s", method)
	}
	if e := obj(v["error"]); e != nil {
		return nil, &rpcError{Name: str(obj(e["data"])["name"]), Message: str(e["message"]), Code: num(e["code"])}
	}
	if v["result"] == nil {
		return nil, fmt.Errorf("empty response for %s", method)
	}
	return v["result"], nil
}

// Tolerant readers: the mod's encoder writes empty Lua tables as [], so nothing assumes a shape.
func obj(x any) map[string]any { m, _ := x.(map[string]any); return m }
func arr(x any) []any          { a, _ := x.([]any); return a }
func str(x any) string         { s, _ := x.(string); return s }
func boolean(x any) bool       { b, _ := x.(bool); return b }
func num(x any) int {
	switch v := x.(type) {
	case float64:
		return int(v)
	case string:
		n, _ := strconv.ParseFloat(strings.ReplaceAll(v, ",", ""), 64)
		return int(n)
	}
	return 0
}
func fnum(x any) float64 {
	switch v := x.(type) {
	case float64:
		return v
	case string:
		n, _ := strconv.ParseFloat(strings.ReplaceAll(v, ",", ""), 64)
		return n
	}
	return 0
}

var (
	numRe   = regexp.MustCompile(`\d+(?:,\d{3})*(?:\.\d+)?`)
	parenRe = regexp.MustCompile(`[(（]([^()（）]*)[)）]`)
	brackRe = regexp.MustCompile(`\[(\d+)\]`)
	bonusRe = regexp.MustCompile(`\+(\d+) extra chips`)
)

func firstNum(t string) (float64, bool) {
	m := numRe.FindString(t)
	if m == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(m, ",", ""), 64)
	return f, err == nil
}

// parenNum reads the number in the last bracketed note, such as "(Currently +12 Mult)".
func parenNum(t string) (float64, bool) {
	all := parenRe.FindAllStringSubmatch(t, -1)
	if len(all) == 0 {
		return 0, false
	}
	return firstNum(all[len(all)-1][1])
}

func findSuit(t string) (Suit, bool) {
	for i, w := range [4][]string{{"Spade", "黑桃"}, {"Heart", "红桃"}, {"Club", "梅花"}, {"Diamond", "方块", "方片"}} {
		for _, x := range w {
			if strings.Contains(t, x) {
				return Suit(i), true
			}
		}
	}
	return 0, false
}

var rankRe = regexp.MustCompile(`\b(10|[2-9]|Jack|Queen|King|Ace)\b`)

func rankWord(w string) uint8 {
	switch w {
	case "Jack":
		return 11
	case "Queen":
		return 12
	case "King":
		return 13
	case "Ace":
		return 14
	}
	n, _ := strconv.Atoi(w)
	return uint8(n)
}

func parsePlayingCard(m map[string]any) Card {
	c := Card{ID: int32(num(m["id"])), Rank: 2}
	v, mod, st := obj(m["value"]), obj(m["modifier"]), obj(m["state"])
	key := str(m["key"])
	su, rk := str(v["suit"]), str(v["rank"])
	if len(key) == 3 && key[1] == '_' {
		if su == "" {
			su = key[:1]
		}
		if rk == "" {
			rk = key[2:]
		}
	}
	if i := strings.Index(suitChars, su); su != "" && i >= 0 {
		c.Suit = Suit(i)
	}
	if rk == "10" {
		rk = "T"
	}
	if i := strings.Index(rankChars, rk); rk != "" && i >= 2 {
		c.Rank = uint8(i)
	}
	c.Enh = map[string]Enh{"BONUS": EBonus, "MULT": EMult, "WILD": EWild, "GLASS": EGlass, "STEEL": ESteel, "STONE": EStone, "GOLD": EGold, "LUCKY": ELucky}[strings.ToUpper(str(mod["enhancement"]))]
	c.Seal = map[string]Seal{"RED": SRed, "BLUE": SBlue, "GOLD": SGold, "PURPLE": SPurple}[strings.ToUpper(str(mod["seal"]))]
	c.Ed = parseEdition(mod)
	c.Debuff, c.Down = boolean(st["debuff"]), boolean(st["hidden"])
	if v["bonus"] != nil {
		c.Bonus = int16(num(v["bonus"]))
	} else if x := bonusRe.FindStringSubmatch(str(v["effect"])); x != nil {
		n, _ := strconv.Atoi(x[1])
		c.Bonus = int16(n)
	}
	return c
}

func parseEdition(mod map[string]any) Edition {
	e := strings.ToUpper(str(mod["edition"]))
	switch {
	case strings.HasPrefix(e, "FOIL"):
		return EdFoil
	case strings.HasPrefix(e, "HOLO"):
		return EdHolo
	case strings.HasPrefix(e, "POLY"):
		return EdPoly
	case strings.HasPrefix(e, "NEG"):
		return EdNeg
	}
	return EdNone
}

// parseJoker reads a Joker and its live counter from the card text.
func parseJoker(m map[string]any) (Joker, bool) {
	k, ok := jokerByKey[str(m["key"])]
	if !ok {
		return Joker{Kind: JJoker}, false
	}
	j := newJoker(k)
	mod, st, cost := obj(m["modifier"]), obj(m["state"]), obj(m["cost"])
	j.ID = int32(num(m["id"]))
	j.Ed = parseEdition(mod)
	j.Eternal, j.Rental = boolean(mod["eternal"]), boolean(mod["rental"])
	j.Perish = int8(num(mod["perishable"]))
	j.Debuff = boolean(st["debuff"])
	j.Cost = 2 * num(cost["sell"])
	t := str(obj(m["value"])["effect"])
	switch k {
	case JIceCream, JPopcorn, JRamen, JSelzer, JTurtleBean, JRocket:
		if n, ok := firstNum(t); ok {
			j.N = n
		}
	case JLoyaltyCard:
		n, ok := parenNum(t)
		if !ok {
			n = 0 // "Active!"
		}
		j.N = n
	case JCeremonial, JGreenJoker, JRideTheBus, JRedCard, JFlash, JTrousers, JRunner, JSquare, JCastle, JWee, JConstellation,
		JMadness, JVampire, JHologram, JObelisk, JLuckyCat, JCampfire, JGlass, JHitTheRoad, JCaino, JYorick, JInvisible,
		JFortuneTeller, JThrowback:
		if n, ok := parenNum(t); ok {
			j.N = n
		}
	}
	switch k {
	case JYorick:
		if x := brackRe.FindStringSubmatch(t); x != nil {
			n, _ := strconv.Atoi(x[1])
			j.T = uint8(max(0, 23-n))
		}
	case JIdol:
		j.T2, _ = findSuit(t)
		if w := rankRe.FindString(t); w != "" {
			j.T = rankWord(w)
		}
	case JAncient, JCastle:
		j.T, _ = findSuit(t)
	case JMail:
		for _, w := range rankRe.FindAllString(strings.ReplaceAll(t, "$5", ""), -1) {
			j.T = rankWord(w)
		}
	case JTodoList:
		best := 0
		for h, n := range handNames {
			if strings.Contains(t, n) && len(n) > best {
				best, j.T = len(n), HandType(h)
			}
		}
	}
	// Newer local adapters expose the same numbers shown on the card.
	// Keep the text reader above for older adapters and the bundled mock.
	v := obj(m["value"])
	if v["counter"] != nil {
		j.N = fnum(v["counter"])
	}
	if i := strings.Index(suitChars, str(v["target_suit"])); i >= 0 && str(v["target_suit"]) != "" {
		if k == JIdol {
			j.T2 = Suit(i)
		} else if k == JAncient || k == JCastle {
			j.T = uint8(i)
		}
	}
	if i := strings.Index(rankChars, str(v["target_rank"])); i >= 2 && (k == JMail || k == JIdol) {
		j.T = uint8(i)
	}
	if k == JTodoList && v["target_hand"] != nil {
		for i, h := range handNames {
			if h == str(v["target_hand"]) {
				j.T = uint8(i)
				break
			}
		}
	}
	if k == JYorick && v["discard_progress"] != nil {
		j.T = uint8(min(22, max(0, num(v["discard_progress"]))))
	}
	return j, true
}

func consByKey(k string) CKind {
	for i := range cKeys {
		if cKeys[i] == k && i > 0 {
			return CKind(i)
		}
	}
	return CNone
}

// tracker remembers what the interface does not report.
type tracker struct {
	full     []Card
	played   map[int32]bool
	ante     int
	last     CKind
	skips    int
	tarots   int
	runPlays int
	bossOff  bool
	mouth    int8
	gros     bool
	unknown  map[string]bool
}

func newTracker() *tracker {
	return &tracker{played: map[int32]bool{}, mouth: -1, unknown: map[string]bool{}}
}

func baseHandsDisc(d Deck, stake int, v *[NumV]bool) (h, c int) {
	h, c = 4, 3
	switch d {
	case DRed:
		c++
	case DBlue:
		h++
	case DBlack:
		h--
	}
	if stake >= 4 {
		c--
	}
	for _, x := range []Voucher{VGrabber, VNachoTong} {
		if v[x] {
			h++
		}
	}
	for _, x := range []Voucher{VWasteful, VRecyclomancy} {
		if v[x] {
			c++
		}
	}
	if v[VHieroglyph] {
		h--
	}
	if v[VPetroglyph] {
		c--
	}
	return
}

var voucherByName = func() map[string]Voucher {
	m := map[string]Voucher{}
	for i := 1; i < int(NumV); i++ {
		m[vKeys[i]] = Voucher(i)
	}
	return m
}()

// parseState turns the interface's game state into the bot's own.
func (tr *tracker) parseState(g map[string]any) (*State, string) {
	s := &State{Mouth: -1}
	name := str(g["state"])
	for i, n := range deckNames {
		if strings.EqualFold(n, str(g["deck"])) {
			s.Deck = Deck(i)
		}
	}
	for i, n := range stakeNames {
		if strings.EqualFold(n, str(g["stake"])) {
			s.Stake = i
		}
	}
	s.Ante, s.Round, s.Money, s.Won = num(g["ante_num"]), num(g["round_num"]), num(g["money"]), boolean(g["won"])
	s.Endless = s.Won
	if s.Ante != tr.ante {
		tr.ante = s.Ante
		tr.played = map[int32]bool{}
	}
	for k := range obj(g["used_vouchers"]) {
		if v, ok := voucherByName[k]; ok {
			s.Vouchers[v] = true
		}
	}
	for i := range s.Hands {
		h := obj(obj(g["hands"])[handNames[i]])
		s.Hands[i] = HandInfo{Level: max(1, num(h["level"])), Played: num(h["played"]), PlayedRound: num(h["played_this_round"])}
		s.PlayedRun += s.Hands[i].Played
	}
	rd := obj(g["round"])
	s.HandsLeft, s.DiscLeft = num(rd["hands_left"]), num(rd["discards_left"])
	s.PlayedRound, s.DiscUsed = num(rd["hands_played"]), num(rd["discards_used"])
	s.RerollCost, s.Chips = num(rd["reroll_cost"]), fnum(rd["chips"])
	// blinds
	bl := obj(g["blinds"])
	s.Blind = 0
	found := false
	for i, k := range [3]string{"small", "big", "boss"} {
		b := obj(bl[k])
		st := str(b["status"])
		if !found && st != "DEFEATED" && st != "SKIPPED" {
			s.Blind, found = i, true
			s.Need = fnum(b["score"])
		}
		if i < 2 {
			for t := range tagNames {
				if t > 0 && tagNames[t] == str(b["tag_name"]) {
					s.Tags[i] = Tag(t)
				}
			}
		} else {
			for x := range bosses {
				if x > 0 && bosses[x].Name == str(b["name"]) {
					s.Boss = Boss(x)
				}
			}
		}
	}
	if !found { // the boss is beaten and the next ante's blinds are not drawn yet
		s.Boss = BNone
	}
	// Jokers and consumables
	ja := obj(g["jokers"])
	for _, x := range arr(ja["cards"]) {
		j, ok := parseJoker(obj(x))
		if !ok {
			tr.unknown[str(obj(x)["key"])] = true
			j.Debuff = true // a Joker from another mod: keep it, count on nothing from it
		}
		s.JHidden = s.JHidden || boolean(obj(obj(x)["state"])["hidden"])
		switch j.Kind {
		case JIdol:
			s.IdolR, s.IdolS = j.T, j.T2
		case JMail:
			s.MailR = j.T
		case JAncient:
			s.AncientS = j.T
		case JCastle:
			s.CastleS = j.T
		case JFortuneTeller:
			tr.tarots = int(j.N)
			j.N = 0
		case JThrowback:
			tr.skips = int(math.Round((j.N - 1) / 0.25))
			j.N = 0
		}
		s.Jokers = append(s.Jokers, j)
	}
	s.Slots = num(ja["limit"]) - (len(s.Jokers) - s.usedJ())
	ca := obj(g["consumables"])
	neg := 0
	for _, x := range arr(ca["cards"]) {
		m := obj(x)
		c := Consumable{Kind: consByKey(str(m["key"])), ID: int32(num(m["id"])), Cost: 2 * num(obj(m["cost"])["sell"])}
		c.Neg = parseEdition(obj(m["modifier"])) == EdNeg
		if c.Neg {
			neg++
		}
		s.Cons = append(s.Cons, c)
	}
	s.CSlots = num(ca["limit"]) - neg
	// cards
	cards := func(k string) (out []Card) {
		for _, x := range arr(obj(g[k])["cards"]) {
			out = append(out, parsePlayingCard(obj(x)))
		}
		return
	}
	s.Hand, s.Draw = cards("hand"), cards("cards")
	for i, x := range arr(obj(g["hand"])["cards"]) {
		s.Hand[i].Forced = boolean(obj(obj(x)["state"])["highlight"])
	}
	switch name {
	case "BLIND_SELECT":
		s.Phase = PhBlind
	case "SELECTING_HAND":
		s.Phase = PhHand
	case "ROUND_EVAL":
		s.Phase = PhCash
	case "SHOP":
		s.Phase = PhShop
	case "SMODS_BOOSTER_OPENED", "TAROT_PACK", "PLANET_PACK", "SPECTRAL_PACK", "STANDARD_PACK", "BUFFOON_PACK":
		s.Phase = PhPack
	case "GAME_OVER":
		s.Phase = PhOver
	}
	if s.Phase != PhHand {
		tr.bossOff, tr.mouth = false, -1
	}
	if s.Phase == PhHand {
		in, had := map[int32]bool{}, map[int32]bool{}
		for _, c := range tr.full {
			had[c.ID] = true
		}
		for _, p := range [2][]Card{s.Hand, s.Draw} {
			for i := range p {
				in[p[i].ID] = true
				if !had[p[i].ID] { // made during the round (Certificate, DNA, Marble Joker)
					tr.full = append(tr.full, p[i])
				}
			}
		}
		for _, c := range tr.full {
			if !in[c.ID] {
				s.Gone = append(s.Gone, c)
			}
		}
		// The Cerulean Bell keeps one card selected; any other highlight is only a leftover
		if s.Boss != BCerulean || s.Blind != 2 {
			for i := range s.Hand {
				s.Hand[i].Forced = false
			}
		}
	} else if s.Phase != PhCash && len(s.Draw)+len(s.Hand) > 0 {
		tr.full = append(append([]Card(nil), s.Draw...), s.Hand...)
	}
	for _, p := range [3][]Card{s.Hand, s.Draw, s.Gone} {
		for i := range p {
			p[i].Played = tr.played[p[i].ID]
		}
	}
	s.StartDeck = 52
	if s.Deck == DAbandoned {
		s.StartDeck = 40
	}
	if s.Phase == PhHand && s.boss() == BMouth && tr.mouth < 0 {
		for i, h := range s.Hands {
			if h.PlayedRound > 0 {
				tr.mouth = int8(i)
				break
			}
		}
	}
	s.BossOff, s.Mouth, s.LastTP, s.Skips, s.Tarots, s.GrosGone = tr.bossOff, tr.mouth, tr.last, tr.skips, tr.tarots, tr.gros
	s.HandsMax, s.DiscMax = baseHandsDisc(s.Deck, s.Stake, &s.Vouchers)
	size := num(obj(g["hand"])["limit"])
	if size == 0 {
		size = 8
	}
	s.HandSize = size
	for i := range s.Jokers {
		s.HandSize -= handSizeOf(&s.Jokers[i])
	}
	if s.Phase == PhHand && s.boss() == BManacle {
		s.HandSize++
	}
	// shop
	for _, x := range arr(obj(g["shop"])["cards"]) {
		s.Shop = append(s.Shop, tr.parseItem(obj(x)))
	}
	for _, x := range arr(obj(g["vouchers"])["cards"]) {
		s.ShopV = append(s.ShopV, voucherByName[str(obj(x)["key"])])
	}
	for _, x := range arr(obj(g["packs"])["cards"]) {
		s.Packs = append(s.Packs, parsePack(obj(x)))
	}
	for _, x := range arr(obj(g["pack"])["cards"]) {
		s.PackItems = append(s.PackItems, tr.parseItem(obj(x)))
	}
	s.PackPicks = 1
	if stats := obj(g["bot_stats"]); stats != nil {
		if stats["skips"] != nil {
			s.Skips = num(stats["skips"])
			tr.skips = s.Skips
		}
		if stats["tarots"] != nil {
			s.Tarots = num(stats["tarots"])
			tr.tarots = s.Tarots
		}
		if l := consByKey(str(stats["last_used"])); l != CNone {
			s.LastTP = l
			tr.last = l
		}
		s.UnusedDisc = num(stats["unused_discards"])
		s.PackPicks = max(1, num(stats["pack_choices"]))
		s.Rerolls = max(0, num(stats["rerolls"]))
		s.FreeRolls = max(0, num(stats["free_rerolls"]))
		if boolean(stats["boss_rerolled"]) {
			s.BossRolls = 1
		}
		for n := min(32, num(stats["double_tags"])); n > 0; n-- {
			s.Pending = append(s.Pending, TagDouble)
		}
		if s.Phase == PhHand {
			if need := fnum(stats["need"]); need > 0 {
				s.Need = need
			}
			if boolean(stats["disabled"]) {
				s.BossOff = true
			}
			matchLiveDeckSize(s, stats)
		}
	}
	for _, group := range [][]Item{s.Shop, s.PackItems} {
		for _, it := range group {
			if it.Kind != ItJoker {
				continue
			}
			j := it.Joker
			switch j.Kind {
			case JMail:
				s.MailR = j.T
			case JAncient:
				s.AncientS = j.T
			case JCastle:
				s.CastleS = j.T
			case JIdol:
				s.IdolR, s.IdolS = j.T, j.T2
			}
		}
	}
	return s, name
}

// The tracker knows what left our hand but cannot distinguish an ordinary
// discard from a destruction or reconstruct a round joined midway. Erosion
// uses the public change in the size of the entire deck. Express that delta
// relative to the cards represented in this snapshot without fabricating
// any missing cards, suits or ranks. This offset is local to the snapshot.
func matchLiveDeckSize(s *State, stats map[string]any) {
	original, current := num(stats["original_size"]), num(stats["current_size"])
	visible := len(s.Draw) + len(s.Hand)
	if original <= 0 || current <= 0 || current < visible {
		return
	}
	s.StartDeck = visible + len(s.Gone) + (original - current)
}

func (tr *tracker) parseItem(m map[string]any) Item {
	it := Item{Cost: num(obj(m["cost"])["buy"])}
	key := str(m["key"])
	switch {
	case strings.HasPrefix(key, "j_"):
		j, ok := parseJoker(m)
		if !ok {
			tr.unknown[key] = true
			j.Debuff = true
		}
		if j.Cost <= 0 {
			j.Cost = it.Cost
		}
		it.Kind, it.Joker = ItJoker, j
	case strings.HasPrefix(key, "c_"):
		it.Kind, it.Cons = ItCons, consByKey(key)
	default:
		it.Kind, it.Card = ItCard, parsePlayingCard(m)
	}
	return it
}

func parsePack(m map[string]any) Pack {
	key := str(m["key"])
	p := Pack{Kind: PkStandard, Cost: num(obj(m["cost"])["buy"])}
	for i, n := range packNames {
		if strings.Contains(key, "_"+n+"_") {
			p.Kind = PackKind(i)
		}
	}
	for i, n := range sizeNames {
		if strings.Contains(key, "_"+n) {
			p.Size = uint8(i)
		}
	}
	return p
}

// send carries out one decision and returns the new raw state.
func (c *client) send(s *State, a Action) (any, error) {
	ints := func(x []int) []int {
		if x == nil {
			return []int{}
		}
		return x
	}
	switch a.Kind {
	case ASelect:
		return c.call("select", nil)
	case ABossReroll:
		return c.call("reroll", map[string]any{"boss": true})
	case ASkipBlind:
		return c.call("skip", nil)
	case ACashOut:
		return c.call("cash_out", nil)
	case ANextRound:
		return c.call("next_round", nil)
	case AReroll:
		return c.call("reroll", nil)
	case ABuy:
		return c.call("buy", map[string]any{"card": a.Idx})
	case ABuyVoucher:
		return c.call("buy", map[string]any{"voucher": a.Idx})
	case ABuyPack:
		return c.call("buy", map[string]any{"pack": a.Idx})
	case ASellJoker:
		return c.call("sell", map[string]any{"joker": a.Idx})
	case ASellCons:
		return c.call("sell", map[string]any{"consumable": a.Idx})
	case AOrder:
		return c.call("rearrange", map[string]any{"jokers": ints(a.Cards)})
	case AUse:
		p := map[string]any{"consumable": a.Idx}
		if len(a.Cards) > 0 {
			p["cards"] = a.Cards
		}
		return c.call("use", p)
	case APick:
		p := map[string]any{"card": a.Idx}
		if len(a.Cards) > 0 {
			p["targets"] = a.Cards
		}
		return c.call("pack", p)
	case ASkipPack:
		return c.call("pack", map[string]any{"skip": true})
	case ADiscard:
		return c.call("discard", map[string]any{"cards": ints(a.Cards)})
	case APlay:
		sorted := true
		for i := 1; i < len(a.Cards); i++ {
			sorted = sorted && a.Cards[i] > a.Cards[i-1]
		}
		if sorted {
			return c.call("play", map[string]any{"cards": ints(a.Cards)})
		}
		// cards score from left to right as they lie in the hand, so move them into order first
		in := map[int]bool{}
		order := append([]int(nil), a.Cards...)
		for _, x := range a.Cards {
			in[x] = true
		}
		for i := range s.Hand {
			if !in[i] {
				order = append(order, i)
			}
		}
		cards := make([]int, len(a.Cards))
		if _, err := c.call("rearrange", map[string]any{"hand": order}); err != nil {
			return nil, err
		}
		for i := range cards {
			cards[i] = i
		}
		return c.call("play", map[string]any{"cards": cards})
	}
	return nil, fmt.Errorf("%s is not supported by the interface", actNames[a.Kind])
}

func (tr *tracker) note(s *State, a Action) {
	switch a.Kind {
	case APlay:
		for _, i := range a.Cards {
			tr.played[s.Hand[i].ID] = true
		}
		if s.boss() == BMouth && tr.mouth < 0 {
			pl, _ := s.take(a.Cards)
			ht, _, _ := classify(pl, s.NewEnv(0, 0).fl)
			tr.mouth = int8(ht)
		}
	case AUse, APick:
		k := CNone
		if a.Kind == AUse {
			k = s.Cons[a.Idx].Kind
		} else if s.PackItems[a.Idx].Kind == ItCons {
			k = s.PackItems[a.Idx].Cons
		}
		if isTarot(k) {
			tr.tarots++
		}
		if isTarot(k) || isPlanet(k) {
			tr.last = k
		}
	case ASkipBlind:
		tr.skips++
	case ASellJoker:
		if s.Phase == PhHand && s.Blind == 2 && (s.Jokers[a.Idx].Kind == JLuchador || s.Boss == BVerdant) {
			tr.bossOff = true
		}
	}
}

func describe(s *State, a Action) string {
	t := actNames[a.Kind]
	at := func(idx []int) string {
		x := ""
		for _, i := range idx {
			if i < len(s.Hand) {
				if s.Hand[i].Down {
					x += " ??"
				} else {
					x += " " + s.Hand[i].String()
				}
			}
		}
		return x
	}
	switch a.Kind {
	case APlay, ADiscard:
		t += at(a.Cards)
	case ABuy:
		t += " " + s.Shop[a.Idx].String() + fmt.Sprintf(" $%d", s.Shop[a.Idx].Cost)
	case ABuyVoucher:
		t += " " + vKeys[s.ShopV[a.Idx]]
	case ABuyPack:
		t += " " + s.Packs[a.Idx].String()
	case ASellCons:
		t += " " + cKeys[s.Cons[a.Idx].Kind]
	case ASellJoker:
		t += " " + s.Jokers[a.Idx].Name()
	case AUse:
		t += " " + cKeys[s.Cons[a.Idx].Kind] + at(a.Cards)
	case APick:
		t += " " + s.PackItems[a.Idx].String() + at(a.Cards)
	}
	if a.Why != "" {
		t += "  (" + a.Why + ")"
	}
	return t
}

// scoreLog compares every predicted score with what the game awarded.
type scoreLog struct {
	path                  string
	exact, within, random int
	off                   int
}

func (l *scoreLog) check(s *State, a Action, before, after float64, over bool) {
	env := s.NewEnv(s.HandsLeft-1, s.DiscLeft)
	pl, held := s.take(a.Cards)
	for i := range held { // the round is over for this hand, so compare with the real cards
		for k := range s.Hand {
			if s.Hand[k].ID == held[i].ID {
				held[i] = s.Hand[k]
			}
		}
	}
	want := env.previewPlay(pl, held, nil, nil)
	got := after - before
	if over && got <= 0 {
		return // the round's score was already reset
	}
	switch {
	case math.Abs(got-want) <= 1:
		l.exact++
		return
	case randomEnv(env, pl) || env.boss == BCrimson:
		l.random++
		return
	case math.Abs(got-want) <= 0.02*want:
		l.within++
	default:
		l.off++
	}
	if l.path == "" {
		return
	}
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	json.NewEncoder(f).Encode(map[string]any{"predicted": want, "actual": got, "played": fmt.Sprint(pl), "held": fmt.Sprint(held),
		"jokers": s.jokerText(), "boss": bosses[env.boss].Name, "hand_level": s.Hands[first3(classify(pl, env.fl))].Level, "money": s.Money})
}
func first3(a HandType, _ uint16, _ uint8) HandType { return a }

type liveOpts struct {
	pause   time.Duration
	quiet   bool
	log     *scoreLog
	endless bool
	params  Params
}

// playLive plays one run to its end.
func playLive(c *client, raw any, seed uint64, o liveOpts) (*State, error) {
	b := NewSearchBot(o.params, seed)
	tr := newTracker()
	fails, idle, refreshed := 0, 0, 0
	key := runKey(obj(raw))
	paused := false
	cleared := false
	for {
		g := obj(raw)
		s, name := tr.parseState(g)
		if name != "GAME_OVER" && (name == "MENU" || runKey(g) != key) {
			return s, errAnotherRun
		}
		if userPaused(g) && name != "GAME_OVER" {
			if !paused && !o.quiet {
				fmt.Println("游戏已暂停，等待你继续。")
			}
			paused = true
			b.queue = nil
			time.Sleep(350 * time.Millisecond)
			r, err := c.readCurrent()
			if err != nil {
				return s, err
			}
			raw = r
			continue
		}
		if paused && !o.quiet {
			fmt.Println("继续接手当前牌局。")
		}
		paused = false
		if !cleared && passedEight(g, false) {
			cleared = true
			if o.endless && !o.quiet && s.Phase != PhOver {
				fmt.Println("已经通过第 8 底注，继续无尽模式。")
			}
		}
		s.Won = cleared
		if s.Phase == PhOver || (cleared && !o.endless) {
			return s, nil
		}
		if !activeScreen(g) {
			if idle++; idle > 150 {
				return s, fmt.Errorf("the game has been in state %q for too long", name)
			}
			time.Sleep(200 * time.Millisecond)
			r, err := c.readCurrent()
			if err != nil {
				return s, err
			}
			raw = r
			continue
		}
		idle = 0
		var a Action
		if s.Phase == PhCash {
			a = Action{Kind: ACashOut}
		} else {
			a = safeAct(b, s)
		}
		if fails > 0 { // the last choice was refused: take the plain way on
			b.queue = nil
			switch s.Phase {
			case PhShop:
				a = Action{Kind: ANextRound, Why: "after a refused step"}
			case PhPack:
				a = Action{Kind: ASkipPack, Why: "after a refused step"}
			case PhBlind:
				a = Action{Kind: ASelect}
			case PhHand:
				env := s.NewEnv(s.HandsLeft-1, s.DiscLeft)
				if pl := b.allPlays(s, env); len(pl) > 0 {
					a = Action{Kind: APlay, Cards: pl[0].cards, Why: "after a refused step"}
				}
			}
		}
		description := ""
		if !o.quiet {
			line := fmt.Sprintf("ante %d %-12s $%-3d %6.0f/%-6.0f h%d d%d | ", s.Ante, s.blindName(), s.Money, s.Chips, s.Need, s.HandsLeft, s.DiscLeft)
			description = line + describe(s, a)
		}
		if o.pause > 0 {
			time.Sleep(o.pause)
		}
		r, err := c.send(s, a)
		// A refresh cancels a decision before it reaches the game.
		// Log the attempted move only once it has actually been sent.
		if e, ok := err.(*rpcError); !o.quiet && (!ok || e.Name != "CLIENT_REFRESH") && !errors.Is(err, errAnotherRun) {
			fmt.Println(description)
		}
		if errors.Is(err, errAnotherRun) {
			return s, err
		}
		if refused, ok := err.(*rpcError); ok {
			b.queue = nil
			if refused.Name == "CLIENT_REFRESH" {
				// The launcher did not send the move because the board changed.
				if refreshed++; refreshed > 32 {
					return s, fmt.Errorf("game changed too often while deciding")
				}
				time.Sleep(100 * time.Millisecond)
			} else {
				if fails++; fails > 5 {
					return s, fmt.Errorf("the game refused several steps in a row: %v", err)
				}
				fmt.Printf("  refused: %v\n", err)
			}
			r, err = c.readCurrent()
			if err != nil {
				return s, err
			}
			raw = r
			continue
		}
		if err != nil || needsConfirmation(g, obj(r), a) {
			b.queue = nil
			if !o.quiet {
				fmt.Println("尚未确认动作结果，正在核对牌局进度。")
			}
			r, err = c.confirmChange(g, a)
			if err != nil {
				return s, err
			}
			if !o.quiet {
				fmt.Println("已确认动作完成，继续本局。")
			}
		}
		refreshed = 0
		fails = 0
		tr.note(s, a)
		if a.Kind == APlay && o.log != nil {
			n := obj(r)
			o.log.check(s, a, s.Chips, fnum(obj(n["round"])["chips"]), str(n["state"]) != "SELECTING_HAND")
		}
		raw = r
		if a.Kind == ASkipBlind && skipWait > 0 && str(obj(r)["state"]) == "BLIND_SELECT" {
			// Only free packs can keep the next choice in flight this long.
			maxWait := min(skipWait, 140*time.Millisecond)
			if s.Blind >= 0 && s.Blind < 2 {
				switch s.Tags[s.Blind] {
				case TagCharm, TagMeteor, TagBuffoon, TagStandard, TagEthereal:
					maxWait = skipWait
				}
			}
			deadline := time.Now().Add(maxWait)
			for time.Now().Before(deadline) {
				time.Sleep(min(140*time.Millisecond, time.Until(deadline)))
				next, readErr := c.readCurrent()
				if readErr != nil {
					return s, readErr
				}
				raw = next
				if str(obj(raw)["state"]) != "BLIND_SELECT" {
					break
				}
			}
		}
	}
}

var skipWait = 1500 * time.Millisecond

// safeAct keeps a run alive if a decision hits a state the code did not expect.
func safeAct(b *SearchBot, s *State) (a Action) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("  internal error, playing safe:", r)
			b.queue = nil
			switch s.Phase {
			case PhBlind:
				a = Action{Kind: ASelect}
			case PhPack:
				a = Action{Kind: ASkipPack}
			case PhShop:
				a = Action{Kind: ANextRound}
			default:
				a = Action{Kind: APlay, Cards: []int{0}}
			}
		}
	}()
	return b.Act(s)
}

func live(args []string) {
	fs := flag.NewFlagSet("play", flag.ExitOnError)
	host := fs.String("host", "127.0.0.1", "address of the BalatroBot mod")
	port := fs.Int("port", 12346, "port of the BalatroBot mod")
	runs := fs.Int("runs", 1, "how many runs to play")
	deck := fs.String("deck", "RED", "deck")
	stake := fs.String("stake", "WHITE", "stake")
	seed := fs.String("seed", "", "game seed for the first run (random if empty)")
	gold := fs.Bool("gold", false, "try to win on Gold Stake: Checkered Deck unless -deck is given, new runs until one is won")
	until := fs.Bool("until-win", false, "keep starting runs until one is won (at most 1000, or -runs)")
	resume := fs.Bool("resume", false, "carry on with the run that is already open")
	endless := fs.Bool("endless", false, "continue after the ante 8 win")
	pause := fs.Int("pause", 0, "milliseconds to wait before each move, to watch it play")
	quiet := fs.Bool("quiet", false, "only print results")
	think := fs.Float64("think", 2, "search effort; 1 is what the simulator tests use")
	logf := fs.String("scorelog", "score-differences.jsonl", "file for hands whose real score differed from the prediction")
	set := fs.String("set", "", "comma separated settings, name=value")
	fs.Parse(args)
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	if *gold {
		*stake, *until = "GOLD", true
		if !given["deck"] {
			*deck = "CHECKERED"
		}
	}
	if *until && !given["runs"] {
		*runs = 1000
	}
	c := &client{url: fmt.Sprintf("http://%s:%d", *host, *port), hc: http.Client{Timeout: 19 * time.Second}}
	if _, err := c.call("health", nil); err != nil {
		if *resume {
			fmt.Fprintln(os.Stderr, "暂时无法连接游戏。")
			os.Exit(3)
		}
		fmt.Fprintf(os.Stderr, "No answer from the game at %s.\nStart it first with: uvx balatrobot serve --fast\n(%v)\n", c.url, err)
		os.Exit(1)
	}
	p := DefaultParams()
	p.Deals = max(6, min(60, int(float64(p.Deals)**think)))
	p.Roll1, p.Roll2, p.Roll3 = int(float64(p.Roll1)**think), int(float64(p.Roll2)**think), int(float64(p.Roll3)**think)
	for _, kv := range strings.Split(*set, ",") {
		if kv != "" {
			if err := setParam(&p, kv); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
		}
	}
	d, st := deckNames[parseDeck(*deck)], stakeNames[parseStake(*stake)]
	log := &scoreLog{path: *logf}
	wins, done, sum := 0, 0, 0
	for i := 0; i < *runs; i++ {
		var raw any
		var err error
		if *resume && i == 0 {
			raw, err = c.readCurrent()
		} else {
			if _, err = c.call("menu", nil); err == nil {
				q := map[string]any{"deck": d, "stake": st}
				if *seed != "" && i == 0 {
					q["seed"] = *seed
				}
				raw, err = c.call("start", q)
			}
		}
		if err != nil {
			if *resume && i == 0 && errors.Is(err, errReadUnavailable) {
				os.Exit(3)
			}
			fmt.Fprintln(os.Stderr, "could not start a run:", err)
			os.Exit(1)
		}
		gameSeed := str(obj(raw)["seed"])
		s, err := playLive(c, raw, uint64(time.Now().UnixNano()), liveOpts{pause: time.Duration(*pause) * time.Millisecond, quiet: *quiet, log: log, params: p, endless: *endless})
		if err != nil {
			if *resume && errors.Is(err, errReadUnavailable) {
				os.Exit(3)
			}
			fmt.Fprintln(os.Stderr, "stopped:", err)
			os.Exit(1)
		}
		done++
		sum += min(8, s.Ante)
		res := "lost"
		if s.Won {
			wins++
			res = "WON"
		}
		fmt.Printf("run %d seed %s: %s at ante %d | wins %d of %d, average ante %.2f | scores: %d exact, %d with luck, %d off\n", i+1, gameSeed, res, s.Ante,
			wins, done, float64(sum)/float64(done), log.exact, log.random, log.within+log.off)
		if *until && s.Won {
			break
		}
	}
}
