package main

// Recover from a lost HTTP response by reading the board again. Actions are
// not idempotent: issuing the same play, purchase, or sale twice is unsafe.

import (
	"errors"
	"fmt"
	"reflect"
	"time"
)

var errAnotherRun = errors.New("the player returned to the menu or changed runs")
var errReadUnavailable = errors.New("could not refresh the current state")

type liveKey struct {
	seed, deck, stake string
	run               int
}

func runKey(g map[string]any) liveKey {
	return liveKey{str(g["seed"]), str(g["deck"]), str(g["stake"]), num(obj(g["bot_stats"])["run_no"])}
}
func userPaused(g map[string]any) bool {
	st := obj(g["bot_stats"])
	victory := boolean(st["win_screen"]) && boolean(g["won"]) && str(g["state"]) == "ROUND_EVAL"
	return boolean(st["paused"]) && !victory
}

// The game can set won while resolving a losing hand on the ante-eight
// boss. A terminal flag alone must not turn that loss into a victory.
// A win already observed at payout stays recorded after an endless loss.
func passedEight(g map[string]any, cleared bool) bool {
	if cleared || num(g["ante_num"]) > 8 {
		return true
	}
	if !boolean(g["won"]) {
		return false
	}
	switch str(g["state"]) {
	case "ROUND_EVAL":
		return true
	case "GAME_OVER":
		// The original simulator ends a win immediately at cash-out.
		// Its mock omits the real game's screen metadata.
		_, live := g["bot_stats"]
		return !live
	}
	return false
}
func activeScreen(g map[string]any) bool {
	switch str(g["state"]) {
	case "BLIND_SELECT", "ROUND_EVAL", "SHOP", "GAME_OVER":
		return true
	case "SELECTING_HAND":
		return len(arr(obj(g["hand"])["cards"])) > 0
	case "SMODS_BOOSTER_OPENED", "TAROT_PACK", "PLANET_PACK", "SPECTRAL_PACK", "STANDARD_PACK", "BUFFOON_PACK":
		return len(arr(obj(g["pack"])["cards"])) > 0
	}
	return false
}
func (c *client) readCurrent() (r any, err error) {
	for i := 0; i < 3; i++ {
		if i > 0 {
			time.Sleep(time.Duration(i) * 180 * time.Millisecond)
		}
		r, err = c.call("gamestate", nil)
		if err == nil && str(obj(r)["state"]) != "" {
			return r, nil
		}
		if errors.Is(err, errAnotherRun) {
			return nil, err
		}
		if err == nil {
			err = errors.New("incomplete game state")
		}
	}
	return nil, fmt.Errorf("%w: %v", errReadUnavailable, err)
}
func cardKeys(g map[string]any, area string) []string {
	cards := arr(obj(g[area])["cards"])
	x := make([]string, len(cards))
	for i, z := range cards {
		m := obj(z)
		x[i] = fmt.Sprint(num(m["id"]), "/", str(m["key"]))
	}
	return x
}

func advanced(before, after map[string]any, a Action) bool {
	if str(after["state"]) == "GAME_OVER" {
		return true
	}
	if runKey(before) != runKey(after) || !activeScreen(after) {
		return false
	}
	if before["state"] != after["state"] || num(before["round_num"]) != num(after["round_num"]) ||
		num(before["ante_num"]) != num(after["ante_num"]) {
		return true
	}
	r0, r1 := obj(before["round"]), obj(after["round"])
	diff := func(area string) bool { return !reflect.DeepEqual(cardKeys(before, area), cardKeys(after, area)) }
	switch a.Kind {
	case APlay:
		// Rearranging a hand may have completed without the play.
		return num(r0["hands_left"]) != num(r1["hands_left"]) || num(r0["hands_played"]) != num(r1["hands_played"]) || fnum(r0["chips"]) != fnum(r1["chips"])
	case ADiscard:
		return num(r0["discards_left"]) != num(r1["discards_left"]) || num(r0["discards_used"]) != num(r1["discards_used"])
	case ASellJoker, AOrder:
		return diff("jokers")
	case ASellCons, AUse:
		return diff("consumables")
	case ABuy:
		return diff("shop")
	case ABuyPack:
		return diff("packs")
	case ABuyVoucher:
		return diff("vouchers")
	case APick, ASkipPack:
		return diff("pack") || num(obj(before["bot_stats"])["pack_choices"]) != num(obj(after["bot_stats"])["pack_choices"])
	case AReroll:
		return diff("shop") || num(before["money"]) != num(after["money"]) || num(r0["reroll_cost"]) != num(r1["reroll_cost"])
	case ABossReroll, ASkipBlind:
		return !reflect.DeepEqual(before["blinds"], after["blinds"]) || num(before["money"]) != num(after["money"])
	}
	return false
}

// A syntactically successful response can still describe the position just
// before an action. Never hand this stale snapshot to the next decision.
func needsConfirmation(before, after map[string]any, a Action) bool {
	if str(after["state"]) == "" {
		return true
	}
	if str(after["state"]) == "MENU" || runKey(before) != runKey(after) {
		return false // the main loop handles the switch to another run
	}
	return activeScreen(after) && !advanced(before, after, a)
}

// Confirmation requires two consistent snapshots. Polling is read-only. If
// nothing changed, leave the launcher waiting for the player or a later update.
func (c *client) confirmChange(before map[string]any, a Action) (any, error) {
	var prev map[string]any
	for n := 0; n < 12; n++ {
		if n > 0 {
			time.Sleep(210 * time.Millisecond)
		}
		r, err := c.readCurrent()
		if err != nil {
			if errors.Is(err, errAnotherRun) {
				return nil, errAnotherRun
			}
			// A play may already have been committed. This is not a safe
			// read-only reconnect, even if the verification read also failed.
			return nil, fmt.Errorf("unconfirmed %s: %v", actNames[a.Kind], err)
		}
		g := obj(r)
		if str(g["state"]) == "GAME_OVER" {
			return r, nil
		}
		if runKey(g) != runKey(before) || str(g["state"]) == "MENU" {
			return nil, errAnotherRun
		}
		if advanced(before, g, a) {
			if prev != nil && prev["state"] == g["state"] && num(prev["round_num"]) == num(g["round_num"]) && !advanced(prev, g, a) {
				return r, nil
			}
			prev = g
		} else {
			prev = nil
		}
	}
	return nil, fmt.Errorf("no confirmed progress after %s", actNames[a.Kind])
}
