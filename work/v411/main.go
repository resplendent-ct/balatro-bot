package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"reflect"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// GreedyBot is the yardstick: it plays the highest-scoring hand, discards everything outside its
// best group when behind, and buys the first Joker, planet or pack it can afford.
type GreedyBot struct{}

func (GreedyBot) Name() string { return "greedy" }
func (GreedyBot) Act(s *State) Action {
	switch s.Phase {
	case PhBlind:
		return Action{Kind: ASelect}
	case PhPack:
		for i, it := range s.PackItems {
			if it.Kind == ItJoker && (s.usedJ() < s.Slots || it.Joker.Ed == EdNeg) || it.Kind == ItCard ||
				it.Kind == ItCons && !needsHand(it.Cons) && s.CanUse(it.Cons, nil) {
				return Action{Kind: APick, Idx: i}
			}
		}
		return Action{Kind: ASkipPack}
	case PhShop:
		for i := range s.Cons {
			if !needsHand(s.Cons[i].Kind) && s.CanUse(s.Cons[i].Kind, nil) {
				return Action{Kind: AUse, Idx: i}
			}
		}
		for i, it := range s.Shop {
			if it.Cost <= s.Money && (it.Kind == ItJoker && s.usedJ() < s.Slots || it.Kind == ItCons && isPlanet(it.Cons) && s.usedC() < s.CSlots) {
				return Action{Kind: ABuy, Idx: i}
			}
		}
		for i, p := range s.Packs {
			if !p.Sold && p.Cost <= s.Money && (p.Kind == PkBuffoon && s.usedJ() < s.Slots || p.Kind == PkCelestial) {
				return Action{Kind: ABuyPack, Idx: i}
			}
		}
		return Action{Kind: ANextRound}
	}
	b := &SearchBot{}
	e := s.NewEnv(s.HandsLeft-1, s.DiscLeft)
	pl := b.allPlays(s, e)
	if len(pl) == 0 {
		return Action{Kind: APlay, Cards: []int{0}}
	}
	need := s.Need - s.Chips
	if pl[0].score*float64(s.HandsLeft) < need && s.DiscLeft > 0 && len(pl[0].cards) < 5 {
		var keep uint32
		_, _, m := classify(first(s.take(pl[0].cards)), e.fl)
		if pl[0].kind != HighCard {
			for z, i := range pl[0].cards {
				if m&(1<<z) != 0 {
					keep |= 1 << i
				}
			}
		}
		for i := range s.Hand {
			if s.Hand[i].Forced {
				return Action{Kind: APlay, Cards: pl[0].cards}
			}
		}
		if t := e.throwAway(s.Hand, keep); len(t) > 0 {
			return Action{Kind: ADiscard, Cards: t}
		}
	}
	return Action{Kind: APlay, Cards: pl[0].cards}
}
func first(a, _ []Card) []Card { return a }

func setParam(p *Params, kv string) error {
	k, v, ok := strings.Cut(kv, "=")
	if !ok {
		return fmt.Errorf("use name=value, got %q", kv)
	}
	f := reflect.ValueOf(p).Elem().FieldByName(k)
	if !f.IsValid() {
		return fmt.Errorf("no setting called %q", k)
	}
	x, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return err
	}
	if f.Kind() == reflect.Int {
		f.SetInt(int64(x))
	} else {
		f.SetFloat(x)
	}
	return nil
}

func makeBot(name string, p Params, seed uint64) Bot {
	switch name {
	case "greedy":
		return GreedyBot{}
	case "search":
		return NewSearchBot(p, seed)
	}
	fmt.Fprintln(os.Stderr, "unknown bot", name)
	os.Exit(2)
	return nil
}

func parseDeck(d string) Deck {
	for i, n := range deckNames {
		if strings.EqualFold(n, d) {
			return Deck(i)
		}
	}
	fmt.Fprintln(os.Stderr, "unknown deck", d, "- choose from", strings.Join(deckNames[:], " "))
	os.Exit(2)
	return 0
}
func parseStake(d string) int {
	for i, n := range stakeNames {
		if strings.EqualFold(n, d) {
			return i
		}
	}
	fmt.Fprintln(os.Stderr, "unknown stake", d, "- choose from", strings.Join(stakeNames[:], " "))
	os.Exit(2)
	return 0
}

func wilson(k, n int) (lo, hi float64) {
	if n == 0 {
		return
	}
	z, p, m := 1.96, float64(k)/float64(n), float64(n)
	c := p + z*z/(2*m)
	r := z * math.Sqrt(p*(1-p)/m+z*z/(4*m*m))
	return (c - r) / (1 + z*z/m), (c + r) / (1 + z*z/m)
}

func bench(args []string) {
	fs := flag.NewFlagSet("bench", flag.ExitOnError)
	n := fs.Int("n", 200, "number of runs")
	from := fs.Uint64("seed", 1, "first seed")
	bot := fs.String("bot", "search", "search or greedy")
	deck := fs.String("deck", "RED", "deck")
	stake := fs.String("stake", "WHITE", "stake")
	set := fs.String("set", "", "comma separated settings, name=value")
	verbose := fs.Bool("v", false, "one line per run")
	fs.Parse(args)
	p := DefaultParams()
	for _, kv := range strings.Split(*set, ",") {
		if kv != "" {
			if err := setParam(&p, kv); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
		}
	}
	d, st := parseDeck(*deck), parseStake(*stake)
	res := make([]*Sim, *n)
	var wg sync.WaitGroup
	ch := make(chan int)
	t0 := time.Now()
	workers := min(*n, runtime.GOMAXPROCS(0))
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range ch {
				seed := *from + uint64(i)
				res[i] = Run(makeBot(*bot, p, seed), seed, d, st, nil)
			}
		}()
	}
	for i := 0; i < *n; i++ {
		ch <- i
	}
	close(ch)
	wg.Wait()
	wins, sum := 0, 0
	var by [10]int
	lost := map[string]int{}
	var use [NumHands]int
	for i, g := range res {
		a := g.Ante
		if g.Won {
			wins++
			a = 9
		} else {
			lost[g.Stats.LostTo]++
		}
		if a < 0 {
			a = 0
		}
		sum += min(a, 8)
		by[min(a, 9)]++
		for t := range use {
			use[t] += g.Stats.HandUse[t]
		}
		if *verbose {
			fmt.Printf("seed %d: won=%v ante %d lost to %s (%.0f%%) $%d best %.0f | %s\n", *from+uint64(i), g.Won, g.Ante, g.Stats.LostTo, 100*g.Stats.LostBy, g.Money, g.Stats.Best, g.jokerText())
		}
	}
	lo, hi := wilson(wins, *n)
	fmt.Printf("%s bot, %s deck, %s stake, %d runs from seed %d\n", *bot, *deck, *stake, *n, *from)
	fmt.Printf("  won %d of %d = %.1f%% (95%% range %.1f-%.1f%%)   average ante reached %.2f   %.2fs a run\n", wins, *n,
		100*float64(wins)/float64(*n), 100*lo, 100*hi, float64(sum)/float64(*n), time.Since(t0).Seconds()*float64(workers)/float64(*n))
	fmt.Printf("  lost in ante:")
	for a := 0; a <= 8; a++ {
		if by[a] > 0 {
			fmt.Printf("  %d:%d", a, by[a])
		}
	}
	type kv struct {
		k string
		v int
	}
	var l []kv
	for k, v := range lost {
		l = append(l, kv{k, v})
	}
	sort.Slice(l, func(a, b int) bool { return l[a].v > l[b].v || l[a].v == l[b].v && l[a].k < l[b].k })
	fmt.Printf("\n  lost to:")
	for i, x := range l {
		if i < 10 {
			fmt.Printf("  %s %d", x.k, x.v)
		}
	}
	fmt.Printf("\n  hands:")
	for t := range use {
		if use[t] > 0 {
			fmt.Printf("  %s %d", handNames[t], use[t])
		}
	}
	fmt.Println()
}

func watch(args []string) {
	fs := flag.NewFlagSet("sim", flag.ExitOnError)
	seed := fs.Uint64("seed", 1, "seed")
	bot := fs.String("bot", "search", "search or greedy")
	deck := fs.String("deck", "RED", "deck")
	stake := fs.String("stake", "WHITE", "stake")
	why := fs.Bool("why", false, "show the value of every shop option")
	set := fs.String("set", "", "comma separated settings, name=value")
	fs.Parse(args)
	p := DefaultParams()
	for _, kv := range strings.Split(*set, ",") {
		if kv != "" {
			if err := setParam(&p, kv); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
		}
	}
	b := makeBot(*bot, p, *seed)
	if sb, ok := b.(*SearchBot); ok && *why {
		sb.Explain = func(t string) { fmt.Println(t) }
	}
	g := Run(b, *seed, parseDeck(*deck), parseStake(*stake), func(t string) { fmt.Println(t) })
	fmt.Printf("won=%v ante=%d money=$%d best hand %.0f\n", g.Won, g.Ante, g.Money, g.Stats.Best)
}

func main() {
	debug.SetGCPercent(400)
	if len(os.Args) < 2 {
		usage()
		return
	}
	switch os.Args[1] {
	case "bench":
		bench(os.Args[2:])
	case "play":
		live(os.Args[2:])
	case "mock":
		serveMock(os.Args[2:])
	case "sim":
		watch(os.Args[2:])
	default:
		usage()
	}
}

func usage() {
	fmt.Println(`Balatro bot. Commands:
  play   play the real game through the BalatroBot mod   (play -h for options)
  sim    play one simulated run and print every move     (sim -h)
  bench  play many simulated runs and print results      (bench -h)
  mock   serve the simulator as if it were the game      (mock -h)`)
}
