package main

import "math"

// A nearly empty purse can hide the best purchase. Compare the final
// line-up, including the exact sale proceeds, against doing nothing. Never
// sell for speculative rerolls and never count a credit limit after sale.
func (m *market) bridgeUpgrade(threshold float64) (sell int, next Action) {
	s := m.s
	cash := s.Money - s.debtFloor()
	if m.p.Bridge <= 0 || s.Ante < 2 || s.JHidden || len(s.Jokers) == 0 || cash >= 10 || s.Phase != PhShop {
		return -1, Action{}
	}
	type purchase struct {
		act     Action
		cost    int
		hand    HandType
		voucher Voucher
	}
	var candidates []purchase
	main := engineHand(s)
	if s.usedC() < s.CSlots {
		for i, it := range s.Shop {
			if it.Kind != ItCons || !isPlanet(it.Cons) || it.Cost <= cash {
				continue
			}
			h := planetHand[it.Cons]
			if h == main || s.Hands[h].Level >= 3 || s.hasJ(JConstellation) {
				candidates = append(candidates, purchase{act: Action{Kind: ABuy, Idx: i, Why: "upgrade the scoring hand"}, cost: it.Cost, hand: h})
			}
		}
	}
	cost := s.price(10, EdNone)
	if cash < cost {
		for i, v := range s.ShopV {
			switch v {
			case VGrabber, VNachoTong, VRecyclomancy, VWasteful, VPaintBrush, VPalette:
				candidates = append(candidates, purchase{act: Action{Kind: ABuyVoucher, Idx: i, Why: "additional round resources"}, cost: cost, voucher: v})
			}
		}
	}
	if len(candidates) == 0 {
		return -1, Action{}
	}
	sell = -1
	best := math.Max(threshold, .01) + .07*(1-m.stress) + .022
	for i, j := range s.Jokers {
		if j.Eternal || j.Kind == JInvisible || j.Kind == JMrBones || j.Kind == JLuchador || j.Kind == JCreditCard {
			continue
		}
		for _, p := range candidates {
			if s.Money+j.SellValue()-afterSaleFloor(s, i) < p.cost {
				continue
			}
			g := m.delta(func(t *State) {
				t.Money += j.SellValue() - p.cost
				t.Jokers = append(t.Jokers[:i:i], t.Jokers[i+1:]...)
				growCampfire(t)
				switch p.voucher {
				case VNone:
					t.Hands[p.hand].Level++
					for k := range t.Jokers {
						if u := &t.Jokers[k]; u.Kind == JConstellation && !u.Debuff {
							u.N += .1
						}
					}
				case VGrabber, VNachoTong:
					t.HandsMax++
				case VWasteful, VRecyclomancy:
					t.DiscMax++
				case VPaintBrush, VPalette:
					t.HandSize++
				}
			})
			if g > best {
				best, sell, next = g, i, p.act
			}
		}
	}
	return sell, next
}
