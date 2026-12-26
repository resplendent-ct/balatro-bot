// Automatic play inside the project's local rule simulator only.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"time"
)

const maxRestarts = 3

var zhTags = [NumTag]string{"", "罕见", "稀有", "负片", "闪箔", "镭射", "多彩", "投资", "优惠券", "Boss", "标准", "吊饰", "流星", "丑角", "便利", "垃圾", "空灵", "代金券", "双倍", "杂耍", "D6", "填充", "速度", "轨道", "经济"}
var zhDeck = [NumDeck]string{"红", "蓝", "黄", "绿", "黑", "魔法", "星云", "幽灵", "废弃", "方格", "黄道", "彩绘", "浮雕", "等离子", "古怪"}
var zhStake = [8]string{"白", "红", "绿", "黑", "蓝", "紫", "橙", "金"}

// The selector sees two public tags and one counter, never the remaining cards,
// the shop contents or the seed. It applies only before the first action.
func retryOpening(s, b Tag, count int) bool {
	if count < 0 || count >= maxRestarts || s == TagNone || b == TagNone || s >= NumTag || b >= NumTag || tagMinAnte(s) > 1 || tagMinAnte(b) > 1 {
		return false
	}
	return s != TagInvestment && s != TagHolo && s != TagCoupon && s != TagFoil && b != TagInvestment
}

type trial struct {
	Seed                                              uint64
	Deck, Stake                                       string
	Retries                                           int
	Tags                                              [][2]Tag
	Won                                               bool
	Ante, PeakAnte, Round, Actions, AtClear, Refusals int
	Best                                              float64
	LostTo                                            string
	Jokers                                            string
}

func playSettings() Params {
	p := DefaultParams()
	p.Deals, p.Roll1, p.Roll2, p.Roll3 = 60, 16, 48, 120
	return p
}

func opening(first uint64, deck Deck, stake int, screen bool) (*Sim, trial) {
	r := trial{Deck: deckNames[deck], Stake: stakeNames[stake], PeakAnte: 1}
	for {
		r.Seed = first + uint64(r.Retries)
		g := NewSim(r.Seed, deck, stake)
		pair := [2]Tag{g.Tags[0], g.Tags[1]}
		r.Tags = append(r.Tags, pair)
		if !screen || !retryOpening(pair[0], pair[1], r.Retries) {
			return g, r
		}
		r.Retries++
	}
}

func automatic(g *Sim, r *trial, b Bot, show func(string)) error {
	g.Log = show
	for g.Phase != PhOver && g.Stats.Actions < 20000 {
		a := Action{Kind: ACashOut}
		if g.Phase != PhCash {
			a = b.Act(&g.State)
		}
		// Keep the normal ante-eight strategy up to the decisive hand.
		// In this simulator winRound runs inside Do, before the payout screen.
		wasWon := g.Won
		if a.Kind == APlay && g.Ante >= 8 && g.Blind == 2 {
			g.Endless = true
		}
		err := g.Do(a)
		g.Endless = g.Won
		if err != nil {
			r.Refusals++
			if r.Refusals > 50 {
				return fmt.Errorf("操作被连续拒绝，已单独记录异常 %v", err)
			}
		}
		if !wasWon && g.Won {
			r.AtClear = g.Stats.Actions
			if show != nil {
				show("已击败第 8 底注 Boss，自动继续无尽。")
			}
		}
		r.PeakAnte = max(r.PeakAnte, g.Ante)
	}
	if g.Phase != PhOver || g.Stats.LostTo == "" {
		return fmt.Errorf("未完成结算，未计入通关数")
	}
	r.Won, r.Ante, r.Round, r.Actions = g.Won, g.Ante, g.Round, g.Stats.Actions
	r.Best, r.LostTo, r.Jokers = g.Stats.Best, g.Stats.LostTo, g.jokerText()
	return nil
}

func nameIndex(names []string, name string) int {
	for i, n := range names {
		if strings.EqualFold(n, name) {
			return i
		}
	}
	fmt.Fprintln(os.Stderr, "不支持的选择", name, strings.Join(names, " "))
	os.Exit(2)
	return -1
}

func main() {
	debug.SetGCPercent(180)
	runtime.GOMAXPROCS(1)
	runs := flag.Int("runs", 1, "模拟局数，0 表示持续运行到手动停止")
	from := flag.Uint64("seed", uint64(time.Now().UnixNano()), "第一组模拟编号")
	deckName := flag.String("deck", "CHECKERED", "自动选方格牌组，也可指定其它牌组")
	stakeName := flag.String("stake", "WHITE", "自动选白注，也可指定其它注")
	tags := flag.Bool("tags", true, "最多筛选三次开局")
	machine := flag.Bool("json", false, "输出逐局 JSON")
	verbose := flag.Bool("trace", false, "显示模拟器的每一步")
	delay := flag.Duration("interval", 0, "两局之间的间隔")
	flag.Parse()
	if *runs < 0 || *delay < 0 || flag.NArg() != 0 || *machine && *verbose {
		flag.Usage()
		os.Exit(2)
	}
	deck := Deck(nameIndex(deckNames[:], *deckName))
	stake := nameIndex(stakeNames[:], *stakeName)
	if !*machine {
		fmt.Printf("离线模拟  %s牌组 · %s注   纯规则 V4.1   结算后自动继续无尽\n", zhDeck[deck], zhStake[stake])
		fmt.Println("只运行独立模拟器。按 Control + C 停止。")
	}
	wins, skipped, peak, broken := 0, 0, 0, 0
	var show func(string)
	if *verbose {
		show = func(s string) { fmt.Println(s) }
	}
	encoder := json.NewEncoder(os.Stdout)
	for i := 0; *runs == 0 || i < *runs; i++ {
		if i > 0 && *delay > 0 {
			time.Sleep(*delay)
		}
		// Each game has a separate block of 4 consecutive simulator IDs.
		g, r := opening(*from+uint64(i)*4, deck, stake, *tags)
		skipped += r.Retries
		if !*machine {
			fmt.Printf("\n第 %d 局  模拟编号 %d", i+1, r.Seed)
			for j, t := range r.Tags {
				fmt.Printf("  %s/%s", zhTags[t[0]], zhTags[t[1]])
				if j < r.Retries {
					fmt.Print(" →")
				}
			}
			fmt.Println()
		}
		if err := automatic(g, &r, NewSearchBot(playSettings(), r.Seed), show); err != nil {
			fmt.Fprintln(os.Stderr, "模拟异常", r.Seed, err)
			if *runs > 0 {
				os.Exit(1)
			}
			broken++
			if broken >= 3 {
				os.Exit(1)
			}
			continue
		}
		broken = 0
		if *machine {
			if err := encoder.Encode(r); err != nil {
				os.Exit(1)
			}
			continue
		}
		result := "未通关"
		if r.Won {
			wins++
			result = "已通关并进入无尽"
		}
		peak = max(peak, r.PeakAnte)
		fmt.Printf("%s  最高底注 %d  最高单手 %.4g  共 %d 步\n", result, r.PeakAnte, r.Best, r.Actions)
		fmt.Printf("累计通关 %d/%d（%.1f%%）  另弃开局 %d 次  最高底注 %d\n", wins, i+1, 100*float64(wins)/float64(i+1), skipped, peak)
	}
}
