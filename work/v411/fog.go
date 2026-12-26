package main

import "sort"

func faceDown(s *State, idx []int) bool {
	for _, i := range idx {
		if s.Hand[i].Down {
			return true
		}
	}
	return false
}

// Pool all unobserved ranks into a single inventory, including face-down
// cards in hand. Interchanging two hidden cards must not affect a decision.
// The Mark reveals that the backs are faces, but never their exact ranks.
func publicInventory(s *State) *State {
	n := 0
	for i := range s.Hand {
		if s.Hand[i].Down {
			n++
		}
	}
	t := *s
	if s.JHidden {
		// With Amber Acorn the owned Jokers are still known, but their
		// shuffle is not. Use acquisition order for planning only.
		t.Jokers = append([]Joker(nil), s.Jokers...)
		sort.SliceStable(t.Jokers, func(i, j int) bool {
			a, b := t.Jokers[i], t.Jokers[j]
			if a.ID != b.ID {
				return a.ID < b.ID
			}
			return a.Kind < b.Kind
		})
	}
	pool := append([]Card(nil), s.Draw...)
	for _, c := range s.Hand {
		if c.Down {
			pool = append(pool, c)
		}
	}
	for i := range pool {
		pool[i].Down = false
		pool[i].Forced = false
	}
	sortInventory(pool)
	if n == 0 {
		t.Draw = pool
		return &t
	}
	t.Hand = append([]Card(nil), s.Hand...)
	z := 0
	for i := range t.Hand {
		if t.Hand[i].Down {
			// Placeholders for countCards only. The rollout draws fresh random
			// assignments for every hidden position from the complete inventory.
			c := pool[z]
			z++
			c.Down = true
			c.Forced = s.Hand[i].Forced
			t.Hand[i] = c
		}
	}
	t.Draw = pool[n:]
	return &t
}

func (q *roller) reveal(mark bool) Card {
	if mark {
		n := 0
		for i := range q.draw {
			if q.e.isFace(&q.draw[i]) {
				n++
			}
		}
		if n > 0 {
			pick := q.rng.N(n)
			for i := range q.draw {
				if !q.e.isFace(&q.draw[i]) {
					continue
				}
				if pick > 0 {
					pick--
					continue
				}
				c := q.draw[i]
				q.draw[i] = q.draw[len(q.draw)-1]
				q.draw = q.draw[:len(q.draw)-1]
				q.dc.add(&c, -1)
				return c
			}
		}
	}
	c, _ := q.drawOne()
	return c
}

func hiddenOptions(s *State, e *Env, plays []option, forced int, add func(option)) {
	var backs, known []int
	for i := range s.Hand {
		if s.Hand[i].Down {
			backs = append(backs, i)
		} else {
			known = append(known, i)
		}
	}
	if len(backs) == 0 || forced >= 0 {
		return
	}
	n := min(5, len(backs))
	if s.DiscLeft > 0 {
		add(option{act: ADiscard, cards: backs[:n], why: "replace face-down cards"})
		if len(known) == 0 && s.HandsLeft > 1 && s.boss() == BHouse {
			return
		}
	}
	put := func(k []int) {
		if len(k) > 0 && len(k) <= 5 {
			add(option{act: APlay, cards: k, why: "play by unseen card odds"})
		}
	}
	put(backs[:n])
	if n > 1 {
		put(backs[:1])
	}
	if n >= 3 {
		put(backs[:3])
	}
	// Keep existing rank groups and turn over extra unknown cards.
	groups := [NumHands]bool{}
	for _, o := range plays {
		if groups[o.kind] || len(o.cards) >= 5 {
			continue
		}
		groups[o.kind] = true
		put(append(append([]int{}, o.cards...), backs[:min(n, 5-len(o.cards))]...))
	}
	for su := Suit(0); su < 4; su++ {
		var same []int
		for _, i := range known {
			if flushSuit(&s.Hand[i], su, e.fl.smeared) {
				same = append(same, i)
			}
		}
		if len(same) > 0 && len(same) < 5 && len(same)+n >= 5 {
			put(append(same, backs[:5-len(same)]...))
		}
	}
	if len(known)+n >= 5 && len(known) > 0 {
		sort.SliceStable(known, func(i, j int) bool { return e.cardPower(&s.Hand[known[i]]) > e.cardPower(&s.Hand[known[j]]) })
		put(append(append([]int(nil), known[:5-n]...), backs[:n]...))
	}
}

func sortInventory(pool []Card) {
	sort.Slice(pool, func(i, j int) bool {
		a, b := pool[i], pool[j]
		if a.Suit != b.Suit {
			return a.Suit < b.Suit
		}
		if a.Rank != b.Rank {
			return a.Rank < b.Rank
		}
		if a.Seal != b.Seal {
			return a.Seal < b.Seal
		}
		if a.Enh != b.Enh {
			return a.Enh < b.Enh
		}
		if a.Ed != b.Ed {
			return a.Ed < b.Ed
		}
		if a.Bonus != b.Bonus {
			return a.Bonus < b.Bonus
		}
		if a.Debuff != b.Debuff {
			return !a.Debuff
		}
		if a.Played != b.Played {
			return !a.Played
		}
		return a.ID < b.ID
	})
}
