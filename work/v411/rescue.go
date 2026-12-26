package main

// If changing what Blueprint/Brainstorm copies is sufficient to finish, use
// the hand now rather than discarding it in search of a higher nominal score.
// The usual post-decision ordering pass would miss hands already discarded.
func (b *SearchBot) orderToWin(s *State, plays []option, need float64) (Action, bool) {
	if s.JHidden || s.copies() == 0 || len(s.Jokers) > 7 || b.P.Copy <= 0 {
		return Action{}, false
	}
	for _, c := range s.Hand {
		if c.Down {
			return Action{}, false
		}
	}
	var seen [NumHands]bool
	tried := 0
	for _, o := range plays {
		if seen[o.kind] || o.score <= 0 || (s.HandsLeft > 1 && o.score < need*.19) {
			continue
		}
		if tried >= 3 {
			break
		}
		tried++
		seen[o.kind] = true
		order, ok := b.lineUp(s, o.cards)
		if !ok {
			continue
		}
		t := *s
		t.Jokers = make([]Joker, len(order))
		for i, x := range order {
			t.Jokers[i] = s.Jokers[x]
		}
		e := t.NewEnv(t.HandsLeft-1, t.DiscLeft)
		a := b.playAction(&t, e, o.cards, "finish with the reordered Jokers")
		pl, held := t.take(a.Cards)
		// A lucky roll or a favourable Hook target is not a guarantee.
		if randomEnv(e, pl) || e.previewPlay(pl, held, nil, nil) < need {
			continue
		}
		b.queue = append(b.queue, a)
		b.ordered = ""
		return Action{Kind: AOrder, Cards: order, Why: "copy for a winning hand"}, true
	}
	return Action{}, false
}

// Expected reward from e.g. playing a growing Joker is irrelevant if this
// last hand cannot pass. Leave unknowns, luck and Mr. Bones rescues eligible.
// Don't discard into an empty draw pile or force a non-existent alternative.
func lastChance(s *State, e *Env, opts []option, need float64) []option {
	if s.HandsLeft != 1 || s.DiscLeft <= 0 || len(s.Draw) == 0 || s.JHidden {
		return opts
	}
	discard := false
	for _, o := range opts {
		discard = discard || o.act == ADiscard
	}
	if !discard {
		return opts
	}
	for _, c := range s.Hand {
		if c.Down {
			return opts
		}
	}
	bones := s.hasJ(JMrBones)
	out := opts[:0]
	for _, o := range opts {
		if o.act == APlay && o.score < need && !(bones && o.score+s.Chips >= s.Need*.25) {
			pl, _ := s.take(o.cards)
			if !randomEnv(e, pl) {
				continue
			}
		}
		out = append(out, o)
	}
	return out
}
