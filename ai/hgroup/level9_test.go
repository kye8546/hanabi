package hgroup

import (
	"testing"

	"hanabi/game"
)

// Level 9（Stalling）的範例情境，取自 H-Group 原文 level-9.mdx。
// 座位 0 = Alice、1 = Bob、2 = Cathy；手牌字串由左（slot 1）到右（chop）。

func TestL9DoubleDiscardAvoidance(t *testing.T) {
	// 原文 Double Discard Situation 的範例：Alice 沒事可做，棄掉 chop 上的 r4；Bob 也沒有 play / save clue 可給，
	// 他沒被提示的 chop 可能就是另一張 r4。Lv9 的 Bob 不棄牌，給 Cathy slot 1 的 r5 一個 5 Stall；Lv8 照樣棄 chop。
	// Cathy 知道 Bob 處在 Double Discard Situation，「5」只是 5 Stall，不是要她打 r5
	for _, lv := range []int{8, 9} {
		g, bots := scenarioAt(t, lv, "", "y3 g3 b3 w3 r4", "b4 y4 g2 w2 r3", "r5 g3 b3 y3 w3")
		g.Hints = 5
		force(t, g, game.Discard(4))
		a := step(t, g, bots)
		want := game.Discard(4)
		if lv >= 9 {
			want = game.HintRankTo(2, 5)
		}
		if a != want {
			t.Errorf("Lv%d：Bob 應 %+v，卻做了 %+v", lv, want, a)
		}
		if lv >= 9 {
			if got := step(t, g, bots); got == game.Play(0) {
				t.Errorf("Lv%d：Cathy 不該打出 5 Stall 點到的 r5", lv)
			}
		}
	}
}

func TestL9DDAHardBurn(t *testing.T) {
	// 同上，但 Cathy 的 r5 早已確定是 r5（被提示過），Bob 沒有其他拖延提示：Stall Table 嚴重度 2 允許 Hard Burn，
	// Bob 重新點 r5 拖延，不棄可能是最後一張 r4 的 chop（使用者回報 20261117-152811 t20）。Cathy 不會打出 r5
	g, bots := scenarioAt(t, 9, "", "y3 g3 b3 w3 r4", "b4 y4 g2 w2 r3", "r5 g3 b3 y3 w3")
	g.Hints = 5
	preClued(t, g, bots, 2, 0, idents(t, "r5"))
	force(t, g, game.Discard(4))
	a := step(t, g, bots)
	if a.Type != game.ActHint || a.Target != 2 || !a.Hint.Matches(game.Card{Color: game.Red, Rank: 5}) {
		t.Fatalf("Bob 應重新點 Cathy 的 r5 拖延，卻做了 %+v（%s）", a, bots[1].Why())
	}
	if got := step(t, g, bots); got == game.Play(0) {
		t.Errorf("Cathy 不該打出 r5")
	}
}

func TestL9NoDDAWhenOtherCopyVisible(t *testing.T) {
	// 同上，但另一張 r4 就在 Cathy 手上，Bob 看得到：他的 chop 不可能是 r4，照常棄牌
	g, bots := scenarioAt(t, 9, "", "y3 g3 b3 w3 r4", "b4 y4 g2 w2 r3", "r5 g3 b3 r4 w3")
	g.Hints = 5
	force(t, g, game.Discard(4))
	if a := step(t, g, bots); a != game.Discard(4) {
		t.Errorf("Bob 應棄 chop，卻做了 %+v", a)
	}
}
func TestL9FiveStallClosestToChop(t *testing.T) {
	// 原文 5 Stalls Closest to Chop（位置對調）：Early Game，Alice 只剩 5 Stall 可給。Bob 的 g5 在 slot 3（離 chop 兩張），
	// Cathy 的 w5 在 slot 4（離 chop 一張）。Lv9 必須 5 Stall 最靠近 chop 的那張，提示 Cathy；Lv8 照分數提示比較近的 Bob
	for _, lv := range []int{8, 9} {
		g, bots := scenarioAt(t, lv, "", "y4 g4 b4 w4 r4", "y3 b3 g5 y4 w3", "b3 y3 g3 w5 b4")
		a := step(t, g, bots)
		want := game.HintRankTo(1, 5)
		if lv >= 9 {
			want = game.HintRankTo(2, 5)
		}
		if a != want {
			t.Errorf("Lv%d：Alice 應 %+v，卻做了 %+v", lv, want, a)
		}
	}
}

func TestL9EarlyGameNextMustFiveStall(t *testing.T) {
	// Early Game：Bob 的 chop 是 y2，Bob 能給的提示只有 Cathy 的 r1 和 Cathy slot 3 的 w5（5 Stall）。
	// Alice 給 Cathy 紅色（r1）。Lv8 認為用掉 r1 之後 Bob 就沒有提示可給、會棄 chop，先救 y2；
	// Lv9 的 Early Game 全隊必須做一次 5 Stall，Bob 會 5 Stall w5、不會棄牌，Alice 照樣給 play clue
	for _, lv := range []int{8, 9} {
		g, bots := scenarioAt(t, lv, "", "g4 y4 b4 w4 g3", "y3 b3 g3 w3 y2", "r1 b3 w5 g3 y4")
		a := step(t, g, bots)
		saved := a == game.HintRankTo(1, 2) || a == game.HintColorTo(1, game.Yellow)
		if saved != (lv < 9) {
			t.Errorf("Lv%d：Alice 救 Bob 的 y2 = %v（%+v）", lv, saved, a)
		}
		if lv >= 9 && a != game.HintColorTo(2, game.Red) && a != game.HintRankTo(2, 1) {
			t.Errorf("Lv%d：Alice 應提示 Cathy 的 r1，卻做了 %+v", lv, a)
		}
	}
}

func TestL9EightClueSave(t *testing.T) {
	// 原文 8 Clue Save：提示滿 8（不是第一回合）時，點到不在 slot 1 的新牌可以只是救牌。
	// Alice 提示、Bob 棄牌回到 8 個提示、Cathy 打出 y1；Alice 紅色點到 Cathy slot 4 的 r2，而 Bob 的 finesse position 是 r1。
	// Lv8 讀成 finesse Bob 的 r1，Bob 盲打；Lv9 是 8 Clue Save，Bob 不盲打
	for _, lv := range []int{8, 9} {
		g, bots := scenarioAt(t, lv, "", "g4 y4 b4 w4 g3", "r1 b3 y3 w3 g3", "y1 b4 w4 r2 b3")
		force(t, g, game.HintRankTo(2, 4))
		force(t, g, game.Discard(4))
		force(t, g, game.Play(0))
		force(t, g, game.HintColorTo(2, game.Red))
		if a := step(t, g, bots); (a == game.Play(0)) != (lv < 9) {
			t.Errorf("Lv%d：Bob 盲打 = %v（%+v）", lv, a == game.Play(0), a)
		}
	}
}

// lockBob 讓 Bob 鎖手：slot 1 只知道是紅色，slot 2–3 是 5，slot 4–5 是 4。
func lockBob(t *testing.T, g *game.Game, bots []*Bot) {
	t.Helper()
	preClued(t, g, bots, 1, 0, idents(t, "r1 r2 r3 r4 r5"))
	preClued(t, g, bots, 1, 1, idents(t, "r5 y5 g5 b5 w5"))
	preClued(t, g, bots, 1, 2, idents(t, "r5 y5 g5 b5 w5"))
	preClued(t, g, bots, 1, 3, idents(t, "r4 y4 g4 b4 w4"))
	preClued(t, g, bots, 1, 4, idents(t, "r4 y4 g4 b4 w4"))
}

func TestL9AnxietyPlay(t *testing.T) {
	// 原文 The Anxiety Play：Bob 鎖手、提示 0 個——隊友刻意讓他停在 0 個提示，表示他有一張牌能打。
	// 最可能能打的是只知道是紅色的 slot 1（r1）。Lv9 打出它；Lv8 照舊棄牌
	for _, lv := range []int{8, 9} {
		g, bots := scenarioAt(t, lv, "", "g4 y4 b4 w4 g3", "r1 g5 y5 b4 w4", "y3 b3 g3 w3 y4")
		g.Hints, g.Current = 0, 1
		lockBob(t, g, bots)
		a := step(t, g, bots)
		if got := a == game.Play(0); got != (lv >= 9) {
			t.Errorf("Lv%d：Bob 打出 slot 1 = %v（%+v）", lv, got, a)
		}
	}
}

func TestL9LockedHandSave(t *testing.T) {
	// 原文 Locked Hand Save：鎖手的 Bob 用紅色點到 Cathy chop 上的 r3（不是 critical），Alice 的 finesse position 是 r1、r2。
	// Lv8 讀成 Double Finesse Alice 的 r1、r2；Lv9 只是救下 Cathy 的 chop，Alice 不盲打。
	// （chop 上是 2 時不行：2 能用「2」做優先度 1 的 2 Save，用顏色點它不是 Locked Hand Save，見 TestL9ColorOnChopTwoIsNotLockedHandSave）
	for _, lv := range []int{8, 9} {
		g, bots := scenarioAt(t, lv, "", "r1 r2 b4 w4 g3", "g5 y5 b5 w5 r5", "y4 b4 w4 g4 r3")
		for slot := range 5 {
			known(t, g, bots, 1, slot, []string{"g5", "y5", "b5", "w5", "r5"}[slot])
		}
		g.Hints, g.Current = 5, 1
		force(t, g, game.HintColorTo(2, game.Red))
		force(t, g, game.Discard(3)) // Cathy 棄掉新的 chop（g4）
		if a := step(t, g, bots); (a == game.Play(0)) != (lv < 9) {
			t.Errorf("Lv%d：Alice 盲打 = %v（%+v）", lv, a == game.Play(0), a)
		}
	}
}

func TestL9FeedLockedPlayer(t *testing.T) {
	// 同上，但 Bob 的紅牌是 r3，Anxiety Play 會打錯。提示 0 個，Alice 有大家都知道的 y1：
	// Lv9 的 Alice 不能讓他停在 0 個提示，棄牌換一個提示給他；Lv8 照常打出 y1
	for _, lv := range []int{8, 9} {
		g, bots := scenarioAt(t, lv, "", "y1 y4 b4 w4 g3", "r3 g5 y5 b4 w4", "y3 b3 g3 w3 y4")
		g.Hints = 0
		lockBob(t, g, bots)
		known(t, g, bots, 0, 0, "y1")
		a := step(t, g, bots)
		if got := a.Type == game.ActDiscard; got != (lv >= 9) {
			t.Errorf("Lv%d：Alice 棄牌 = %v（%+v）", lv, got, a)
		}
	}
}

func TestL9SaveCriticalOverFeed(t *testing.T) {
	// 使用者回報 20261030-120740 t30（2 人局）：提示剩 1 個，使用者除了 chop 上剛抽到的 Y5 都已被提示、沒牌可打。
	// 用最後一個提示救 Y5 會讓他鎖手、停在 0 個提示（Anxiety Play 可能打錯）；改棄牌換提示的話，他沒事可做，
	// 下一手就棄掉 Y5（確定少分）。應該救 Y5
	const codes = "h11 p2 h1W p3 h12 p1 h11 p2 h1W p4 h15 p2 d4 h0Y p3 h01 p4 h05 d3 h02 p1 d5 h1B p3 d3 d5 h1R h0Y d1"
	g, bots := replayCodes(t, 2, 1793333260744621000, 9, codes)
	a := bots[1].Act(g.View(1))
	if a.Type != game.ActHint || a.Target != 0 || !a.Hint.Matches(g.Hands[0][0].Card) {
		t.Errorf("AI-1 應該提示使用者救下 Y5，卻做了 %+v（%s）", a, bots[1].Why())
	}
}

func TestL9FillInNoPrompt(t *testing.T) {
	// 使用者回報 20261030-140936 t15（2 人局）：提示滿 8，使用者用「3」補上 AI-1 被黃色點過的 chop 牌的資訊（Fill-In Clue）。
	// AI-1 另一張黃牌是 Y4，Fill-In Clue 不是 play clue，不能讀成 prompt 那張黃牌當 Y2 而打出它
	const codes = "h11 p1 h15 h02 d3 p4 d3 h05 d3 h0Y d3 d3 h1Y d2 h13 h0G d2"
	g, bots := replayCodes(t, 2, 1793340576724361000, 9, codes)
	a := bots[1].Act(g.View(1))
	if a.Type == game.ActPlay && a.Slot == 1 {
		t.Errorf("AI-1 不應該把 Y4 當成被 prompt 的 Y2 打出（%s）", bots[1].Why())
	}
}

func TestL9PlayInsteadOfFeed(t *testing.T) {
	// 使用者回報 20261030-145128 t42（2 人局）：提示剩 1 個，用它救使用者 chop 上的 B2 會讓他鎖手、停在 0 個提示。
	// AI-1 有確定能打的 W5：打出它不用掉提示（還換回一個），不該棄掉已提示的 B3 換提示
	const codes = "h1R h0B p3 h01 p1 h0W p5 h05 h15 p3 d4 h01 p1 h04 d2 d5 d2 h05 h13 d2 h1B d1 h1Y p1 h1G d1 h15 d1 h11 d1 h15 d1 h11 d1 h1B d3 h1W p1 p4 d1 h1W"
	g, bots := replayCodes(t, 2, 1793343088261705000, 9, codes)
	if a := bots[1].Act(g.View(1)); a.Type != game.ActPlay || a.Slot != 0 {
		t.Errorf("AI-1 應該打出 W5，卻做了 %+v（%s）", a, bots[1].Why())
	}
}

func TestL9NoDDAAfterSarcastic(t *testing.T) {
	// 使用者回報 20261030-151814 t27（2 人局）：使用者 Sarcastic Discard 掉 R2（AI-1 已提示的牌裡有 R2），
	// 最後那張 R2 大家都知道在 AI-1 已提示的牌裡，不會在 chop 上：不是 Double Discard Situation
	const codes = "h1Y h0B p1 h02 h15 p4 d4 d4 h12 d2 h1G p1 d4 p3 d4 h05 d3 d3 h12 d2 h1Y d1 h1B h0R h12 p1 d5"
	g, bots := replayCodes(t, 2, 1793344694379233000, 9, codes)
	if bots[1].s.dda != nil {
		t.Errorf("Sarcastic Discard 之後不該是 Double Discard Situation：%+v", *bots[1].s.dda)
	}
	if a := bots[1].Act(g.View(1)); a.Type != game.ActDiscard {
		t.Errorf("AI-1 沒事可做，應該棄 chop，卻做了 %+v（%s）", a, bots[1].Why())
	}
}

func TestL9FillInNoPlanForBystander(t *testing.T) {
	// 使用者回報 20261102-114621 t25（Black 3 人局）：AI-2 棄掉 R3，只剩最後一張，使用者的 chop 可能是它（Double Discard
	// Situation）；使用者用綠色補 AI-2 已提示的 G5、G2 是 Fill-In Clue，不是 play clue。AI-1 看得到焦點是 G5，
	// 不能照實際牌面當成「finesse 我的 G1、G3、G4」而盲打
	const codes = "h21 h05 p5 h11 p4 p4 h12 p3 h1Y h2B p1 p3 h1B p3 h15 d5 p4 d5 h25 h2Y p4 d5 h22 d4 h2G"
	g, bots := replayCodesVariant(t, 3, game.BlackSix, 1793591181031498000, 9, codes)
	if a := bots[1].Act(g.View(1)); a.Type == game.ActPlay {
		t.Errorf("Fill-In Clue 不會叫人盲打，AI-1 卻做了 %+v（%s）", a, bots[1].Why())
	}
}

func TestL9DDAFillInWithoutConnection(t *testing.T) {
	// 使用者回報 20261105-151240 t9：AI-1 棄掉 R4，AI-2 的 chop（實際是最後一張 R4）可能是它，處在 Double Discard Situation。
	// 綠色補使用者已被「5」救下的 G5 是 Fill-In Clue（拖延）：照實際牌面接不上（沒人看得到 G2–G4），旁觀者也不會當成 finesse 自己。
	// 以前被算成「AI-1 會以為要盲打自己的 G2–G4」而不給，AI-2 棄掉最後一張 R4
	g, bots := replayCodes(t, 3, 1793862760616666000, 10, "h2Y h25 p1 h1G p1 h05 h22 d5")
	a := step(t, g, bots)
	if a.Type != game.ActHint || a.Target != 0 {
		t.Fatalf("AI-2 應給使用者拖延提示，卻做了 %+v（%s）", a, bots[2].Why())
	}
	step(t, g, bots) // 使用者：照紀錄沒有後續，讓 bot 代打
	if a := step(t, g, bots); a.Type == game.ActPlay {
		t.Fatalf("AI-1 不應把 Fill-In Clue 當成 finesse 而盲打，卻做了 %+v（%s）", a, bots[1].Why())
	}
}

func TestFeedDiscardDefersFinesse(t *testing.T) {
	// 使用者回報 20261112-093345：t30 綠色點 AI-2 的 G5、Reverse Finesse AI-3 的 G4；t32 提示 0 個、使用者鎖手，
	// AI-3 必須棄牌換提示給他（Level 9），這不算沒接 finesse。以前大家（包括 AI-3 自己）都把 finesse 作廢，AI-3 一直沒盲打
	g, bots := replayCodes(t, 4, 1794447225808113000, 11, "h2R h3G p1 p1 h1R h3R p3 h0R h3B p3 h35 p4 p1 h25 h0W p3 p1 d4 h13 d2 h2B p1 p3 p4 d4 p4 h0Y d3 d1 h2G h0B d3 h15 p3 d2")
	g4 := g.Hands[3][1].Card.ID
	for p := 0; p < 4; p++ {
		bots[p].Act(g.View(p))
		if n := bots[p].s.notes[g4]; !n.finessed || n.poss != idents(t, "g4") {
			t.Errorf("AI-%d 應仍把 AI-3 slot 2 記成被 finesse 的 G4，卻是 finessed=%v %v", p, n.finessed, n.poss.list())
		}
	}
	if a := step(t, g, bots); a != game.Play(1) {
		t.Fatalf("AI-3 應盲打 slot 2 的 G4，卻做了 %+v（%s）", a, bots[3].Why())
	}
}

func TestDDANotWhenLastCopyVisible(t *testing.T) {
	// 使用者回報 20261119-172721 t25：AI-3 棄掉一張 B4，另一張 B4 還在 AI-3 手上，使用者看得到，不是 Double Discard Situation。
	// 他用「5」重新點 AI-1 早被綠色點過、大家都知道是 G5 的牌，是 Tempo Clue：Reverse Finesse AI-2 的 G3、prompt AI-3 的 G4。
	// 以前照提示資訊把使用者當成 DDA，「5」被讀成拖延，AI-2 沒盲打、還用綠色直接提示使用者的 G3
	const codes = "h3G p1 h0R h2B p1 h3R p4 p2 h1G p1 h13 p4 p1 p4 h3Y p3 h1Y p2 d4 h2W p1 p3 p3 d3 h15 d3"
	g, bots := replayCodes(t, 4, 1795080441995189000, 12, codes)
	if a := bots[2].Act(g.View(2)); a.Type != game.ActPlay || a.Slot != 0 {
		t.Errorf("AI-2 應該盲打 slot 1 的 G3，卻做了 %+v（%s）", a, bots[2].Why())
	}
}

func TestL9DDAWithOneHintWhenNextHasPlay(t *testing.T) {
	// 使用者回報 20261120-174355 t15（Rainbow，4 人局）：t14 AI-1 棄掉 B4，AI-2 的 chop 是最後的 B4（Double Discard
	// Situation），提示只剩 1 個。下一位 AI-3 有大家都知道能打的 Y2，用掉最後一個提示也不會逼他棄牌，AI-2 要拖延、不棄 chop
	g, bots := replayCodesVariant(t, 4, game.RainbowSix, 1795167835214864000, 12, "h2Y h01 p4 h02 p2 h22 h3B p4 p3 h3Y h32 p2 h25 d3")
	if c := g.Hands[2][1].Card; c.Color != game.Blue || c.Rank != 4 {
		t.Fatalf("布置錯誤：AI-2 slot 2 應是 B4，卻是 %+v", c)
	}
	if a := step(t, g, bots); a.Type != game.ActHint {
		t.Fatalf("AI-2 在 Double Discard Situation 應給拖延提示，卻做了 %+v（%s）", a, bots[2].Why())
	}
}

func TestL9AnxiousSaveNoOtherClue(t *testing.T) {
	// 使用者回報 20261127-115815 t36：提示剩 1 個，使用者 chop 上是最後一張 Y4、沒牌可打；救它會讓他鎖手（Anxiety Play）
	// 而被擋下，AI-3 改用最後一個提示點 AI-2 的 G3，使用者只能棄掉 Y4。該棄牌換提示，讓他有提示可給別人
	codes := "h11 p3 h3B p4 h2B h3R p4 p4 h15 h05 d3 h24 d3 d4 p1 h2G d3 h21 p4 h2G d3 h2W p2 h02 h21 h32 p1 p2 d2 h05 p2 d4 h1W d4 p4"
	g, bots := replayCodes(t, 4, 1795751895011653000, 13, codes)
	a := bots[3].Act(g.View(3))
	if a.Type != game.ActDiscard {
		t.Fatalf("AI-3 該棄牌換提示，實際 %+v（%s）", a, bots[3].Why())
	}
}

// 使用者回報 20261202-162110 t25：AI-3 棄掉 W3，最後一張在 AI-1 手上（被「3」點到），使用者用綠色點 AI-1 的 G2、
// 要 Reverse Finesse AI-3 的 G1；沒點到的「3」因此確定是 W3，AI-1 知道使用者看得到它、不是 Double Discard Situation，
// 綠色是 play clue，不能直接提示 AI-3 的 G1（Stomping）。
func TestDDANotWhenLastCopyKnownInMyHand(t *testing.T) {
	g, bots := replayCodesVariant(t, 4, game.BlackSix, 1796199670635419000, 13, "h1K h21 p4 h12 h2W p4 p1 h13 h2Y p3 p1 h12 h3Y p4 p4 p2 h15 d1 p4 d4 h24 d1 p2 d4 h1G")
	a := bots[1].Act(g.View(1))
	if a.Type == game.ActHint && a.Target == 3 {
		t.Fatalf("AI-1 不該提示 AI-3（G1 是 Reverse Finesse），卻 %+v（%s）", a, bots[1].Why())
	}
}

// 使用者回報 20261203-101848 t17：t11 綠色點使用者的 G2，t12 AI-3 為別的提示盲打出 R2；t16 AI-3 棄掉 W4，使用者的 chop
// 可能是最後一張 W4，但他手上有大家都知道能打的 G2（別色的盲打、AI-3 之後又輪過，和綠色無關），不是 Double Discard Situation。
// 他重新點 AI-1 兩張 2 的「2」是 Tempo Clue，要 Reverse Finesse AI-3 的 Y1，t20 AI-3 該盲打。
func TestDDANotWhenGiverHasPresumedPlayable(t *testing.T) {
	g, bots := replayCodesVariant(t, 4, game.BlackSix, 1796264328834786000, 13, "h1B h01 h1R h2B p2 p4 p2 h12 p3 h25 h0G p1 h2R p3 p2 d4 h12 d2 h15")
	if a := bots[3].Act(g.View(3)); a != game.Play(0) {
		t.Fatalf("AI-3 該盲打 finesse position 的 Y1，卻 %+v（%s）", a, bots[3].Why())
	}
}

func TestL9FiveStallOverEightClueSave(t *testing.T) {
	// Stall Table：5 Stall（優先度 2）先於 8 Clue Save（優先度 4）。使用者回報 20261210-114831 t28：提示滿 8，
	// 使用者 slot 2、3 是 Y5、R5（都不在 chop 上），AI-3 用紅色 8 Clue Save R5，應該給「5」
	g, bots := replayCodesVariant(t, 4, game.NoVariant, 1796874511690765000, 14,
		"h1W p3 h0W p1 p4 h31 d4 p1 h13 h04 p1 p3 d3 h3W p2 p2 h31 p2 h1W p1 p4 p1 d4 d2 d4 d2 d4")
	if a := step(t, g, bots); a != game.HintRankTo(0, 5) {
		t.Fatalf("AI-3 該用「5」5 Stall 使用者：%+v（%s）", a, bots[3].Why())
	}
}

func TestL9ColorOnChopTwoIsNotLockedHandSave(t *testing.T) {
	// Stall Table：chop 上的 2 能用「2」做 2 Save（優先度 1），鎖手的人用顏色點它就不是 Locked Hand Save（優先度 4），
	// 照 play clue 讀。使用者回報 20261210-173224 t17：使用者鎖手，綠色點 AI-2 chop 上的 G2、要 Reverse Finesse AI-3 的 G1
	g, bots := replayCodesVariant(t, 4, game.NoVariant, 1796895144672145000, 14, "h2W h3Y p4 p2 h2Y h0R p1 p3 h1W p3 h05 p2 h1Y d3 p2 h0W h2G p4 p4")
	if a := step(t, g, bots); a != game.Play(0) {
		t.Fatalf("AI-3 該盲打 finesse position 上的 G1：%+v（%s）", a, bots[3].Why())
	}
}
