package main

// A copied card can carry a second selection marker. Treat all marked
// positions as required. Replacing the last card blindly may undo a prior
// repair when the candidate already contains another required position.
func coversMarked(hand []Card, idx []int) bool {
	for i := range hand {
		if hand[i].Forced && !contains(idx, i) {
			return false
		}
	}
	return true
}

func requireMarked(hand []Card, idx []int) []int {
	changed := false
	for i := range hand {
		if !hand[i].Forced || contains(idx, i) {
			continue
		}
		if !changed {
			dst := make([]int, len(idx), 5)
			copy(dst, idx)
			idx = dst
			changed = true
		}
		if len(idx) < 5 {
			idx = append(idx, i)
			continue
		}
		for j := len(idx) - 1; j >= 0; j-- {
			if !hand[idx[j]].Forced {
				idx[j] = i
				break
			}
		}
	}
	return idx
}
