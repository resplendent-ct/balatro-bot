package main

// A stand-in for the BalatroBot mod: the same interface, served by the simulator. It lets the live
// connection be tested without the game.

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type mock struct {
	g    *Sim
	seed uint64
	odd  int // refuse every odd-th action, to exercise recovery (0 = never)
	n    int
}

func jokerText(j *Joker) string {
	suit := [4]string{"Spade", "Heart", "Club", "Diamond"}[j.T&3]
	rk := func(r uint8) string {
		if r >= 11 {
			return [4]string{"Jack", "Queen", "King", "Ace"}[r-11]
		}
		return fmt.Sprint(r)
	}
	switch j.Kind {
	case JIceCream:
		return fmt.Sprintf("+%g Chips -5 Chips for every hand played", j.N)
	case JPopcorn:
		return fmt.Sprintf("+%g Mult -4 Mult per round played", j.N)
	case JRamen:
		return fmt.Sprintf("X%.2f Mult, loses X0.01 Mult per card discarded", j.N)
	case JSelzer:
		return fmt.Sprintf("Retrigger all cards played for the next %g hands", j.N)
	case JTurtleBean:
		return fmt.Sprintf("+%g hand size, reduces by 1 each round", j.N)
	case JRocket:
		return fmt.Sprintf("Earn $%g at end of round Payout increases by $2 when Boss Blind is defeated", j.N)
	case JLoyaltyCard:
		if j.N == 0 {
			return "X4 Mult every 6 hands played (Active!)"
		}
		return fmt.Sprintf("X4 Mult every 6 hands played (%g remaining)", j.N)
	case JIdol:
		return fmt.Sprintf("Each played %s of %ss gives X2 Mult when scored Card changes every round", rk(j.T), [4]string{"Spade", "Heart", "Club", "Diamond"}[j.T2&3])
	case JAncient:
		return fmt.Sprintf("Each played card with %s suit gives X1.5 Mult when scored, suit changes at end of round", suit)
	case JCastle:
		return fmt.Sprintf("This Joker gains +3 Chips per discarded %s card, suit changes every round (Currently +%g Chips)", suit, j.N)
	case JMail:
		return fmt.Sprintf("Earn $5 for each discarded %s, rank changes every round", rk(j.T))
	case JTodoList:
		return fmt.Sprintf("Earn $4 if poker hand is a %s, poker hand changes at end of round", handNames[j.T])
	case JYorick:
		return fmt.Sprintf("This Joker gains X1 Mult every 23 [%d] cards discarded (Currently X%g Mult)", 23-int(j.T), j.N)
	case JInvisible:
		return fmt.Sprintf("After 2 rounds, sell this card to Duplicate a random Joker (Currently %g/2)", j.N)
	case JGreenJoker, JCeremonial, JRideTheBus, JRedCard, JFlash, JTrousers:
		return fmt.Sprintf("gains Mult (Currently +%g Mult)", j.N)
	case JRunner, JSquare, JWee:
		return fmt.Sprintf("Gains +15 Chips (Currently +%g Chips)", j.N)
	case JConstellation, JMadness, JVampire, JHologram, JObelisk, JLuckyCat, JCampfire, JGlass, JHitTheRoad, JCaino:
		return fmt.Sprintf("This Joker gains X0.25 Mult (Currently X%.4g Mult)", j.N)
	}
	return jokerTable[j.Kind].Name
}

func (m *mock) state() map[string]any {
	s := &m.g.State
	empty := []any{}
	mods := func(ed Edition, seal Seal, enh Enh, et, rent bool, per int8) any {
		o := map[string]any{}
		if ed > 0 {
			o["edition"] = []string{"", "FOIL", "HOLO", "POLYCHROME", "NEGATIVE"}[ed]
		}
		if seal > 0 {
			o["seal"] = []string{"", "GOLD", "RED", "BLUE", "PURPLE"}[seal]
		}
		if enh > 0 {
			o["enhancement"] = []string{"", "BONUS", "MULT", "WILD", "GLASS", "STEEL", "STONE", "GOLD", "LUCKY"}[enh]
		}
		if et {
			o["eternal"] = true
		}
		if rent {
			o["rental"] = true
		}
		if per > 0 {
			o["perishable"] = int(per)
		}
		if len(o) == 0 {
			return empty // the Lua encoder does this
		}
		return o
	}
	flags := func(deb, hid, hi bool) any {
		o := map[string]any{}
		if deb {
			o["debuff"] = true
		}
		if hid {
			o["hidden"] = true
		}
		if hi {
			o["highlight"] = true
		}
		if len(o) == 0 {
			return empty
		}
		return o
	}
	pc := func(c Card, cost int) any {
		eff := ""
		if c.Bonus > 0 {
			eff = fmt.Sprintf("+%d chips +%d extra chips", int(rankChips(c.Rank)), c.Bonus)
		}
		return map[string]any{"id": c.ID, "key": string(suitChars[c.Suit]) + "_" + string(rankChars[c.Rank]), "set": "DEFAULT",
			"value":    map[string]any{"suit": string(suitChars[c.Suit]), "rank": string(rankChars[c.Rank]), "effect": eff},
			"modifier": mods(c.Ed, c.Seal, c.Enh, false, false, 0), "state": flags(c.Debuff, c.Down, c.Forced), "cost": map[string]any{"buy": cost, "sell": 1}}
	}
	jc := func(j Joker, cost int) any {
		text := jokerText(&j)
		if j.Kind == JFortuneTeller {
			text = fmt.Sprintf("+1 Mult per Tarot card used this run (Currently +%d Mult)", s.Tarots)
		}
		if j.Kind == JThrowback {
			text = fmt.Sprintf("X0.25 Mult for each Blind skipped this run (Currently X%g Mult)", 1+0.25*float64(s.Skips))
		}
		return map[string]any{"id": j.ID, "key": jokerTable[j.Kind].Key, "set": "JOKER", "label": jokerTable[j.Kind].Name,
			"value":    map[string]any{"effect": text},
			"modifier": mods(j.Ed, 0, 0, j.Eternal, j.Rental, j.Perish), "state": flags(j.Debuff, s.JHidden, false), "cost": map[string]any{"buy": cost, "sell": j.SellValue()}}
	}
	cc := func(k CKind, id int32, neg bool, cost, sell int) any {
		ed := EdNone
		if neg {
			ed = EdNeg
		}
		return map[string]any{"id": id, "key": cKeys[k], "value": map[string]any{"effect": ""}, "modifier": mods(ed, 0, 0, false, false, 0),
			"state": empty, "cost": map[string]any{"buy": cost, "sell": sell}}
	}
	area := func(cards []any, limit int) any {
		if cards == nil {
			cards = empty
		}
		return map[string]any{"count": len(cards), "limit": limit, "cards": cards}
	}
	item := func(it Item) any {
		switch it.Kind {
		case ItJoker:
			return jc(it.Joker, it.Cost)
		case ItCons:
			return cc(it.Cons, 0, false, it.Cost, 1)
		}
		return pc(it.Card, it.Cost)
	}
	g := map[string]any{"round_num": s.Round, "ante_num": s.Ante, "money": s.Money, "deck": deckNames[s.Deck], "stake": stakeNames[s.Stake],
		"seed": fmt.Sprint(m.seed), "won": s.Won}
	g["state"] = [...]string{"BLIND_SELECT", "SELECTING_HAND", "ROUND_EVAL", "SHOP", "SMODS_BOOSTER_OPENED", "GAME_OVER"}[s.Phase]
	uv := map[string]any{}
	for v := 1; v < int(NumV); v++ {
		if s.Vouchers[v] {
			uv[vKeys[v]] = ""
		}
	}
	g["used_vouchers"] = uv
	if len(uv) == 0 {
		g["used_vouchers"] = empty
	}
	hs := map[string]any{}
	for t := range s.Hands {
		c, mu := s.Hands[t].base(HandType(t))
		hs[handNames[t]] = map[string]any{"level": s.Hands[t].Level, "chips": c, "mult": mu, "played": s.Hands[t].Played, "played_this_round": s.Hands[t].PlayedRound}
	}
	g["hands"] = hs
	rc := s.RerollCost
	if s.FreeRolls > 0 {
		rc = 0
	}
	g["round"] = map[string]any{"hands_left": s.HandsLeft, "hands_played": s.PlayedRound, "discards_left": s.DiscLeft, "discards_used": s.DiscUsed,
		"reroll_cost": rc, "chips": s.Chips}
	bl := map[string]any{}
	for i, k := range [3]string{"small", "big", "boss"} {
		st := "UPCOMING"
		if i < s.Blind {
			st = "DEFEATED"
		} else if i == s.Blind {
			st = map[bool]string{true: "SELECT", false: "CURRENT"}[s.Phase != PhHand]
		}
		b := BNone
		if i == 2 {
			b = s.Boss
		}
		x := map[string]any{"type": strings.ToUpper(k), "status": st, "score": s.needFor(s.Ante, i, b), "name": [3]string{"Small Blind", "Big Blind", bosses[s.Boss].Name}[i]}
		if i < 2 {
			x["tag_name"] = tagNames[s.Tags[i]]
		}
		bl[k] = x
	}
	g["blinds"] = bl
	var a []any
	for _, j := range s.Jokers {
		a = append(a, jc(j, 0))
	}
	g["jokers"] = area(a, s.slotTotal())
	a = nil
	for _, c := range s.Cons {
		a = append(a, cc(c.Kind, c.ID, c.Neg, 0, max(1, c.Cost/2)+c.Extra))
	}
	g["consumables"] = area(a, s.CSlots+len(s.Cons)-s.usedC())
	a = nil
	for _, c := range s.Draw {
		a = append(a, pc(c, 0))
	}
	g["cards"] = area(a, 52)
	a = nil
	for _, c := range s.Hand {
		a = append(a, pc(c, 0))
	}
	g["hand"] = area(a, s.curHandSize())
	a = nil
	for _, it := range s.Shop {
		a = append(a, item(it))
	}
	g["shop"] = area(a, s.shopSize())
	a = nil
	for _, v := range s.ShopV {
		a = append(a, map[string]any{"key": vKeys[v], "cost": map[string]any{"buy": s.price(10, 0), "sell": 1}, "modifier": empty, "state": empty})
	}
	g["vouchers"] = area(a, 1)
	a = nil
	for _, p := range s.Packs {
		if !p.Sold {
			a = append(a, map[string]any{"key": "p_" + packNames[p.Kind] + "_" + sizeNames[p.Size] + "_1", "cost": map[string]any{"buy": p.Cost, "sell": 1}})
		}
	}
	g["packs"] = area(a, 2)
	if s.Phase == PhPack {
		a = nil
		for _, it := range s.PackItems {
			a = append(a, item(it))
		}
		g["pack"] = area(a, 5)
	}
	return g
}

func (m *mock) do(method string, p map[string]any) (any, *rpcError) {
	bad := func(f string, a ...any) *rpcError {
		return &rpcError{Name: "NOT_ALLOWED", Message: fmt.Sprintf(f, a...), Code: -32003}
	}
	ints := func(x any) (out []int) {
		for _, v := range arr(x) {
			out = append(out, num(v))
		}
		return
	}
	switch method {
	case "health":
		return map[string]any{"status": "ok"}, nil
	case "gamestate":
		return m.state(), nil
	case "menu":
		m.g = NewSim(m.seed, DRed, 0)
		g := m.state()
		g["state"] = "MENU"
		return g, nil
	case "start":
		m.seed++
		if s := str(p["seed"]); s != "" {
			m.seed = 0
			for _, c := range s {
				m.seed = m.seed*31 + uint64(c)
			}
		}
		m.g = NewSim(m.seed, parseDeck(str(p["deck"])), parseStake(str(p["stake"])))
		return m.state(), nil
	}
	if m.n++; m.odd > 0 && m.n%m.odd == 0 {
		return nil, bad("refused on purpose")
	}
	var a Action
	switch method {
	case "select":
		a.Kind = ASelect
	case "skip":
		a.Kind = ASkipBlind
	case "cash_out":
		a.Kind = ACashOut
	case "next_round":
		a.Kind = ANextRound
	case "reroll":
		if boolean(p["boss"]) {
			a.Kind = ABossReroll
		} else {
			a.Kind = AReroll
		}
	case "play":
		a = Action{Kind: APlay, Cards: ints(p["cards"])}
		for i := 1; i < len(a.Cards); i++ { // the game scores in hand order, whatever order is sent
			for k := i; k > 0 && a.Cards[k] < a.Cards[k-1]; k-- {
				a.Cards[k], a.Cards[k-1] = a.Cards[k-1], a.Cards[k]
			}
		}
	case "discard":
		a = Action{Kind: ADiscard, Cards: ints(p["cards"])}
	case "use":
		a = Action{Kind: AUse, Idx: num(p["consumable"]), Cards: ints(p["cards"])}
	case "buy":
		if v, ok := p["card"]; ok {
			a = Action{Kind: ABuy, Idx: num(v)}
		} else if v, ok := p["voucher"]; ok {
			a = Action{Kind: ABuyVoucher, Idx: num(v)}
		} else {
			// unsold packs only, as in the game's own shelf
			k := num(p["pack"])
			a = Action{Kind: ABuyPack, Idx: -1}
			for i := range m.g.Packs {
				if !m.g.Packs[i].Sold {
					if k == 0 {
						a.Idx = i
						break
					}
					k--
				}
			}
		}
	case "sell":
		if v, ok := p["joker"]; ok {
			a = Action{Kind: ASellJoker, Idx: num(v)}
		} else {
			a = Action{Kind: ASellCons, Idx: num(p["consumable"])}
		}
	case "pack":
		if boolean(p["skip"]) {
			a.Kind = ASkipPack
		} else {
			a = Action{Kind: APick, Idx: num(p["card"]), Cards: ints(p["targets"])}
		}
	case "rearrange":
		if o := ints(p["hand"]); o != nil {
			if len(o) != len(m.g.Hand) {
				return nil, bad("not a permutation")
			}
			h := make([]Card, len(o))
			for i, x := range o {
				h[i] = m.g.Hand[x]
			}
			m.g.Hand = h
			return m.state(), nil
		}
		a = Action{Kind: AOrder, Cards: ints(p["jokers"])}
	default:
		return nil, bad("unknown method %s", method)
	}
	if err := m.g.Do(a); err != nil {
		return nil, bad("%v", err)
	}
	return m.state(), nil
}

func (m *mock) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var q map[string]any
	json.Unmarshal(raw, &q)
	res, e := m.do(str(q["method"]), obj(q["params"]))
	out := map[string]any{"jsonrpc": "2.0", "id": q["id"]}
	if e != nil {
		out["error"] = map[string]any{"code": e.Code, "message": e.Message, "data": map[string]any{"name": e.Name}}
	} else {
		out["result"] = res
	}
	json.NewEncoder(w).Encode(out)
}

func serveMock(args []string) {
	fs := flag.NewFlagSet("mock", flag.ExitOnError)
	port := fs.Int("port", 12346, "port")
	fs.Parse(args)
	fmt.Printf("simulated game on http://127.0.0.1:%d\n", *port)
	fmt.Println(http.ListenAndServe(fmt.Sprintf("127.0.0.1:%d", *port), &mock{g: NewSim(1, DRed, 0), seed: 1}))
}
