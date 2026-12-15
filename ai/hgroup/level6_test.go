package hgroup

import (
	"strings"
	"testing"

	"hanabi/game"
)

// Level 6（Tempo Clues）的範例情境，取自 H-Group 原文 level-6.mdx 與 Level 6 挑戰題。
// 座位 0 = Alice、1 = Bob、2 = Cathy；手牌字串由左（slot 1）到右（chop）。原文是 4 張手牌，這裡 3 人局是 5 張。

// scenario6 同 scenarioAt，但牌堆補到正常長度（scenarioAt 的牌堆只有 20 張，pace 太低，
// Level 6 會以為是終局、所有 Tempo Clue 都只是拖延）。
func scenario6(t *testing.T, level int, stacks string, hands ...string) (*game.Game, []*Bot) {
	t.Helper()
	g, bots := scenarioAt(t, level, stacks, hands...)
	for i := range 20 {
		c := card(t, "g4")
		c.ID = 1000 + i
		g.Deck = append(g.Deck, c)
	}
	return g, bots
}

// preClued 讓每個 bot 把座位 p 第 slot 張牌記成之前就被提示過（提示本身的資訊是 explicit），
// 用來布置「已被提示、但還不知道確切牌面」的牌。必須在任何人行動之前呼叫。
func preClued(t *testing.T, g *game.Game, bots []*Bot, p, slot int, explicit idSet) {
	t.Helper()
	id := g.Hands[p][slot].Card.ID
	for i, b := range bots {
		if b.s == nil {
			b.s = newState(g.View(i), b.level)
			b.s.sync(g.View(i))
		}
		n := b.s.notes[id]
		n.clued, n.touches, n.giver = true, 1, (p+1)%len(bots)
		n.explicit = explicit & b.s.all
		n.poss = n.explicit & b.s.useful()
	}
}

func TestL6TempoClueChopMove(t *testing.T) {
	// 原文範例：Alice 紅色點到 Bob 的 slot 1、2，Bob 打出 r1；Cathy「2」只補上 slot 2（r2）的資訊、沒點到新牌：
	// 只讓一張牌能打，沒有價值 → Tempo Clue Chop Move，Bob 的 chop（slot 5）被 Chop Move，他打出 r2
	for _, lv := range []int{5, 6} {
		g, bots := scenario6(t, lv, "", "y4 g4 b4 w4 g3", "r1 r2 y3 w3 b3", "y3 b4 w4 g3 b4")
		force(t, g, game.HintColorTo(1, game.Red))
		force(t, g, game.Play(0))
		force(t, g, game.HintRankTo(1, 2))
		chop := g.Hands[1][4].Card.ID
		bots[0].Act(g.View(0))
		if got := bots[0].s.notes[chop].cm; got != (lv >= 6) {
			t.Errorf("Lv%d：Alice 把 Bob 的 chop 記成 Chop Moved = %v", lv, got)
		}
		g.Current = 1
		if a := step(t, g, bots); a != game.Play(1) {
			t.Errorf("Lv%d：Bob 應打出 r2（slot 2），卻做了 %+v", lv, a)
		}
		if got := bots[1].s.notes[chop].cm; got != (lv >= 6) {
			t.Errorf("Lv%d：Bob 把自己的 chop 記成 Chop Moved = %v", lv, got)
		}
	}
}

func TestL6FillingInII(t *testing.T) {
	// 挑戰題 Filling in, II：Bob 只有一張已提示的綠牌（g3），Alice「3」補上它的資訊：只讓一張牌能打，
	// 沒有價值 → Bob 的 chop 被 Chop Move，他打出 g3
	g, bots := scenario6(t, 6, "r4 y2 g2 b2 w5", "y4 g4 b4 w4 r1", "y4 b4 w4 y5 g3", "y1 b1 w1 r1 g1")
	g.Hints = 5
	preClued(t, g, bots, 1, 4, colorSet(game.Green))
	force(t, g, game.HintRankTo(1, 3))
	chop := g.Hands[1][3].Card.ID
	if a := step(t, g, bots); a != game.Play(4) {
		t.Errorf("Bob 應打出 g3（slot 5），卻做了 %+v", a)
	}
	if !bots[1].s.notes[chop].cm {
		t.Error("Bob 的 chop（slot 4）應被 Chop Move")
	}
}

func TestL6TempoClueStallIsNotChopMove(t *testing.T) {
	// Tempo Clue Stall：Alice 提示滿 8（不能棄牌），沒有價值的 Tempo Clue 只是拖延，不 Chop Move
	g, bots := scenario6(t, 6, "r4 y2 g2 b2 w5", "y4 g4 b4 w4 r1", "y4 b4 w4 y5 g3", "y1 b1 w1 r1 g1")
	g.Hints = game.MaxHints
	preClued(t, g, bots, 1, 4, colorSet(game.Green))
	force(t, g, game.HintRankTo(1, 3))
	chop := g.Hands[1][3].Card.ID
	bots[2].Act(g.View(2))
	if bots[2].s.notes[chop].cm {
		t.Error("提示滿 8 時的 Tempo Clue 是 Tempo Clue Stall，不應 Chop Move")
	}
}

func TestL6FillingInI(t *testing.T) {
	// 挑戰題 Filling in, I：Bob 有已提示的藍牌（slot 4）與綠牌（slot 5），Alice「3」把兩張補成 b3、g3：
	// 讓兩張牌能打，是 Valuable Tempo Clue，焦點是最左邊的 b3，不 Chop Move
	g, bots := scenario6(t, 6, "r4 y2 g2 b2 w5", "y4 g4 b4 w4 r1", "y4 b4 w4 b3 g3", "y1 b1 w1 r1 g1")
	g.Hints = 5
	preClued(t, g, bots, 1, 3, colorSet(game.Blue))
	preClued(t, g, bots, 1, 4, colorSet(game.Green))
	force(t, g, game.HintRankTo(1, 3))
	bots[2].Act(g.View(2))
	if bots[2].s.notes[g.Hands[1][2].Card.ID].cm {
		t.Error("Valuable Tempo Clue 不應 Chop Move")
	}
	if a := step(t, g, bots); a.Type != game.ActPlay || a.Slot != 3 && a.Slot != 4 {
		t.Errorf("Bob 應打出 b3 或 g3，卻做了 %+v", a)
	}
}

func TestL6TempoClueCannotBePrompted(t *testing.T) {
	// Valuable Tempo Clue 的第二種：Bob 有兩張已提示的紅牌，「2」補上右邊那張是 r2——現在 prompt r2 會 prompt 到
	// 左邊那張，沒辦法用 prompt 讓它打出，所以有價值，不 Chop Move
	g, bots := scenario6(t, 6, "r1", "y4 g4 b4 w4 g3", "y4 r4 b4 r2 w4", "y3 b4 w4 g3 b4")
	g.Hints = 5
	preClued(t, g, bots, 1, 1, colorSet(game.Red))
	preClued(t, g, bots, 1, 3, colorSet(game.Red))
	force(t, g, game.HintRankTo(1, 2))
	bots[2].Act(g.View(2))
	if bots[2].s.notes[g.Hands[1][4].Card.ID].cm {
		t.Error("沒辦法用 prompt 讓它打出的 Tempo Clue 有價值，不應 Chop Move")
	}
	if a := step(t, g, bots); a != game.Play(3) {
		t.Errorf("Bob 應打出 r2（slot 4），卻做了 %+v", a)
	}
}

func TestL6TempoOrTrash(t *testing.T) {
	// 挑戰題 Tempo or Trash?：r2 已打出，Alice 的 r4、Cathy 的 r3 都已被提示，Bob 的 slot 5 是被救下的 5（r5）。
	// Alice 紅色點到 Bob 新的 slot 1（垃圾 r1）與 slot 5：Tempo Clue 優先於 Trash Chop Move，
	// 只 Chop Move slot 4（TCCM），slot 2、3 不動，slot 1 是已知垃圾
	g, bots := scenario6(t, 6, "r2", "y4 g4 r4 w4 g3", "r1 y4 b4 g4 r5", "y3 r3 w3 g3 b4")
	g.Hints = 5
	preClued(t, g, bots, 0, 2, idents(t, "r4"))
	preClued(t, g, bots, 2, 1, idents(t, "r3"))
	preClued(t, g, bots, 1, 4, rankSet(5))
	force(t, g, game.HintColorTo(1, game.Red))
	bots[1].Act(g.View(1))
	for slot, want := range []bool{false, false, false, true} {
		if got := cmOf(bots[1], g, 1, slot); got != want {
			t.Errorf("Bob 的 slot %d 被 Chop Move = %v，應為 %v", slot+1, got, want)
		}
	}
	if !bots[1].s.notes[g.Hands[1][0].Card.ID].bad {
		t.Error("Bob 的 slot 1 應記成已知垃圾")
	}
}

func TestL6FocusShifting(t *testing.T) {
	// Focus Shifting：Bob 的 slot 1 是已知的 r1、slot 2 是已提示的 3。紅色點到兩張：最左邊那張已經知道能打，
	// 焦點移到 slot 2（r3），要 finesse Cathy 的 r2；Lv5 焦點是 r1，slot 2 只是「紅 3」，Cathy 不盲打
	for _, lv := range []int{5, 6} {
		g, bots := scenario6(t, lv, "y1 g1 b1 w1", "y4 g4 b4 w4 g3", "r1 r3 y4 b4 w4", "r2 b4 w4 g3 y3")
		g.Hints = 5
		preClued(t, g, bots, 1, 0, rankSet(1))
		preClued(t, g, bots, 1, 1, rankSet(3))
		force(t, g, game.HintColorTo(1, game.Red))
		if a := step(t, g, bots); a != game.Play(0) {
			t.Fatalf("Lv%d：Bob 應打出 r1，卻做了 %+v", lv, a)
		}
		a := step(t, g, bots)
		if blind := a == game.Play(0); blind != (lv >= 6) {
			t.Errorf("Lv%d：Cathy 盲打 r2 = %v（行動 %+v）", lv, blind, a)
		}
	}
}

func TestL6DiscardModulation(t *testing.T) {
	// 原文 Discard Modulation：1 全打出、Mid-Game，Bob 的 chop 是 r3（差一張就能打，不能直接救），Cathy 有能打的 b2。
	// Alice 不自己提示 b2，改棄牌，讓 Bob 去提示（他就不會棄掉 r3）；Lv5 直接提示 Cathy
	for _, lv := range []int{5, 6} {
		g, bots := scenario6(t, lv, allOnes, "y4 g4 b4 w4 y3", "y4 w4 b4 r3 w3", "b4 b2 y3 w3 y4")
		midGame(t, g)
		a := step(t, g, bots)
		if discard := a.Type == game.ActDiscard; discard != (lv >= 6) {
			t.Errorf("Lv%d：Alice 棄牌 = %v（行動 %+v）", lv, discard, a)
		}
	}
}

func TestL6OneAwayChopMove(t *testing.T) {
	// The Value of One-Away-From-Playable Cards：Bob 的 chop 是 r3（差一張就能打），不能直接救，但能用 Trash Chop Move 保護
	// （「1」點到 slot 4 的垃圾 y1）。沒有 play clue 可給時 Alice 這樣做；Lv5 不會
	for _, lv := range []int{5, 6} {
		g, bots := scenario6(t, lv, allOnes, "y4 g4 b4 w4 y3", "g4 y4 w4 y1 r3", "y4 b4 w4 g3 b4")
		g.Hints = 5 // 提示滿 8 時是拖延，Lv5 也可能選它
		a := step(t, g, bots)
		if tcm := a == game.HintRankTo(1, 1); tcm != (lv >= 6) {
			t.Errorf("Lv%d：Alice 給 Trash Chop Move = %v（行動 %+v）", lv, tcm, a)
		}
	}
}

func TestL6FocusShiftOverStopClue(t *testing.T) {
	// 使用者的例子：第一回合 Alice 紅色點到 Cathy 的 slot 1、2，slot 1 大家都記成 r1（play clue 的焦點）。
	// 接著 Bob 再紅色點到同樣兩張：沒給新資訊，但 slot 1 已經知道能打，Focus Shifting 讓焦點移到 slot 2 → r2，
	// 是沒有價值的 Tempo Clue，同時 Chop Move Cathy 的 chop。不是叫她別打 r1 的 Stop Clue（Level 3 第 119 行）。
	// prompt 落點雖然只看提示資訊（slot 1 只被紅色點過），但 r1 本來就會被打出去，不擋 r2 的 prompt（使用者的判斷，playsAnyway）
	for _, lv := range []int{5, 6} {
		g, bots := scenario6(t, lv, "", "y4 g4 b4 w4 g3", "y3 b4 w4 g3 b4", "r1 r2 y3 w3 b3")
		force(t, g, game.HintColorTo(2, game.Red))
		force(t, g, game.HintColorTo(2, game.Red))
		r1, r2, chop := g.Hands[2][0].Card.ID, g.Hands[2][1].Card.ID, g.Hands[2][4].Card.ID
		bots[0].Act(g.View(0))
		s := bots[0].s
		if lv >= 6 {
			if s.notes[r1].bad {
				t.Error("Lv6：slot 1 的 r1 不該被當成 Stop Clue 記成壞牌")
			}
			if !s.notes[chop].cm {
				t.Error("Lv6：Cathy 的 chop 應被 Tempo Clue Chop Move")
			}
		} else if s.notes[chop].cm {
			t.Error("Lv5 沒有 Tempo Clue Chop Move")
		}
		g.Current = 2
		if a := step(t, g, bots); lv >= 6 && a != game.Play(0) {
			t.Errorf("Lv%d：Cathy 應先打出 r1，卻做了 %+v", lv, a)
		}
		if p := bots[2].s.notes[r2].poss; lv >= 6 && p != idents(t, "r2") {
			t.Errorf("Lv6：Cathy 應把 slot 2 記成 r2，卻是 %v", p.list())
		}
		if lv >= 6 && !bots[2].s.notes[chop].cm {
			t.Error("Lv6：Cathy 自己也應把 chop 記成 Chop Moved")
		}
	}
}

func TestL6TempoOnSecondOfSameCluedCardsIsValuable(t *testing.T) {
	// 使用者回報 20261020-120718 t24：使用者的 slot 4、5 都只被「3」點過（slot 4 由 t20 的「4」可知是 r3 / b3 / w3、已知能打）。
	// AI-2 白色點 slot 5：要 prompt w3 時會先落在 slot 4（它也可能是 w3），slot 5 輪不到——是有價值的 Tempo Clue，
	// 不 Chop Move 使用者的 chop（以前從使用者的角度跳過已知能打的 slot 4，讀成 TCCM，和兩個 AI 看法不一）
	codes := "h1B h01 p1 p5 p4 h12 p5 p1 d5 h2G h2Y p2 d5 d5 p2 h1R p4 h03 d4 h24 p1 d4 p5 h0W"
	g, bots := replayCodes(t, 3, 1792469238872685000, 6, codes)
	chop := g.Hands[0][2].Card.ID
	me := New("me", 6)
	me.Act(g.View(0))
	bots[1].Act(g.View(1))
	for name, b := range map[string]*Bot{"使用者": me, "AI-1": bots[1]} {
		if b.s.notes[chop].cm {
			t.Errorf("%s 不該把 slot 3 記成被 Chop Move", name)
		}
	}
}

func TestL6ReclueOfDelayedPlayFocusIsTCCM(t *testing.T) {
	// 使用者回報 20261027-145109 t35：t33 黃色點到使用者 slot 2、5，焦點 slot 5 是 Y4 的 delayed play clue（Y1–Y3 都在 AI-2 手上已提示）。
	// 再用「4」點 slot 5 不會讓任何牌多打出（大家都知道它是 Y4、本來就會打），不是有價值的 Tempo Clue：
	// 不在拖延時給就是 Tempo Clue Chop Move，使用者 chop 上的 G3（critical）被保護。以前 AI-1 因為 slot 2 的黃牌會先被 prompt
	// 而當成有價值的 play clue，AI-2 也沒 Chop Move、又花一個提示救 slot 4
	g, bots := replayCodes(t, 3, 1793083869918335000, 8, "h1B p2 h0W p1 h0W h1R p1 p1 h15 d5 d5 d5 p5 d2 d5 h2W h22 p4 p5 h22 p1 h2R d2 p1 h14 p4 d3 d5 p4 d3 h2Y h23 h0Y d4")
	chop := g.Hands[0][3].Card.ID
	if a := step(t, g, bots); a == game.HintRankTo(0, 4) {
		actAll(g, bots)
		for p, b := range bots {
			if p != 0 && !b.s.notes[chop].cm {
				t.Errorf("座位 %d 應把使用者 chop 上的 G3 記成 Chop Moved（「4」是 Tempo Clue Chop Move）", p)
			}
		}
	}
	if a := step(t, g, bots); a.Type == game.ActHint && a.Target == 0 && a.Hint.Matches(g.Hands[0][3].Card) {
		t.Errorf("AI-2 不該再救已被 Chop Move 的 slot 4，卻做了 %+v（%s）", a, bots[2].Why())
	}
}

func TestL6DiscardModulationDiscardsKnownTrash(t *testing.T) {
	// 使用者回報 20261027-151447 t21：AI-2 做 Discard Modulation（讓 AI-1 給 play clue），白色已完成、手上被白色點到的牌是
	// 大家都知道的垃圾，應先棄它，不是棄 chop 上的 Y4
	g, bots := replayCodes(t, 3, 1793085287288853000, 8, "h1G p5 h0G h1W h01 p1 p2 p5 h0W p5 p5 h15 p3 d4 d5 h2W h22 p1 h1B p1")
	if a := step(t, g, bots); a != game.Discard(3) {
		t.Errorf("AI-2 應棄掉 slot 4 的已知垃圾，卻做了 %+v（%s）", a, bots[2].Why())
	}
}

func TestTCCMGiverCannotSeeOwnCard(t *testing.T) {
	// 使用者回報 20261030-173757 t39（Black，3 人局）：AI-2 用「3」點 AI-1 被白色救下的 W3（Tempo Clue），
	// 最後一張 W4 在 AI-2 手上。AI-1 看得到它、早就推得出是 W3，但 AI-2 看不到自己的牌，以為 AI-1 不知道能打：
	// 這是 Tempo Clue Chop Move，兩人都要記成 chop 上的 K5 被 Chop Move
	const codes = "h15 h0K h1G p4 p1 h0G p5 h04 h03 p3 h0W d5 p4 p5 h0B p2 d5 h15 p2 h0R h02 p1 d5 d5 h2K p1 p3 p3 h03 d5 p2 h25 d4 d5 d5 h12 h1W p1 h13"
	g, bots := replayCodesVariant(t, 3, game.BlackSix, 1793353077812745000, 9, codes)
	k5 := g.Hands[1][1].Card.ID
	for p := 1; p < 3; p++ {
		bots[p].Act(g.View(p))
		if !bots[p].s.notes[k5].cm {
			t.Errorf("AI-%d 沒記成 K5 被 Chop Move", p)
		}
	}
}

func TestL6DirectSaveOverTCCMWhenFocusPlaysAnyway(t *testing.T) {
	// 使用者回報 20261105-113110 t5：使用者的「4」已要 prompt AI-2 的 R2、R3；AI-1 用「3」點 R3 做 Tempo Clue Chop Move
	// 保護 chop 上的 Y2。R3 本來就會打出，這個提示只剩 Chop Move——直接用「2」做 2 Save 還有正向資訊，比較好
	g, bots := replayCodes(t, 3, 1793849470322312000, 10, "h21 h2R p2 h24")
	if a := step(t, g, bots); a != game.HintRankTo(2, 2) {
		t.Fatalf("AI-1 應用「2」救 AI-2 chop 上的 Y2，卻做了 %+v（%s）", a, bots[1].Why())
	}
}

func TestL6ReclueOfFocusThatPlaysAfterOwnCardsIsTCCM(t *testing.T) {
	// 使用者回報 20261116-172707 t6（Rainbow，4 人局）：使用者黃色點到 AI-3 新抽的 Y1 和「1」點過的 M1，
	// 焦點可能是 Y1 / M1，或接在自己那張 1 後面的 Y2 / M2——AI-3 打完確定的 1 後一定會打它。
	// 再用「1」點它只是換順序，不是有價值的 Tempo Clue：是 TCCM（AI-3 chop 上的 R4 被 Chop Move），
	// AI-1 不該給，改用「5」救 AI-2 chop 上的 M5
	const codes = "h31 h0R h15 p4 h3Y"
	g, bots := replayCodesVariant(t, 4, game.RainbowSix, 1794821227767716000, 11, codes)
	if a := step(t, g, bots); a != game.HintRankTo(2, 5) {
		t.Fatalf("AI-1 應用「5」救 AI-2 chop 上的 M5，卻做了 %+v（%s）", a, bots[1].Why())
	}
	g, bots = replayCodesVariant(t, 4, game.RainbowSix, 1794821227767716000, 11, codes+" h31")
	chop := g.Hands[3][3].Card.ID
	for p := 1; p < 4; p++ {
		bots[p].Act(g.View(p))
		if !bots[p].s.notes[chop].cm {
			t.Errorf("AI-%d 應把 AI-3 chop 上的 R4 記成被 Chop Move（「1」是 Tempo Clue Chop Move）", p)
		}
	}
}

func TestL6ReclueOfDelayedFocusIsTCCM(t *testing.T) {
	// 使用者回報 20261120-093408 t16（Black，4 人局）：AI-2 的「3」點到使用者 slot 1 與 chop 上的 R3，焦點是 chop，
	// 直接解讀是 R3 / Y3 / B3（B2 在 AI-1 手上、大家都知道），AI-1 打出 B2 後使用者一定會打它。
	// AI-3 再用紅色點它只是換順序（紅色的 prompt 會先落在 slot 1 也不算有價值）：是 TCCM，使用者 chop 上的 G5 被 Chop Move
	const codes = "h2Y h2B h11 p1 h1B p4 p3 p2 h3R p3 p3 p2 h15 p3 h03"
	g, bots := replayCodesVariant(t, 4, game.BlackSix, 1795138448345290000, 12, codes)
	if a := step(t, g, bots); a != game.HintRankTo(0, 5) {
		t.Fatalf("AI-3 應用「5」直接救使用者 chop 上的 G5（有正向資訊），卻做了 %+v（%s）", a, bots[3].Why())
	}
	g, bots = replayCodesVariant(t, 4, game.BlackSix, 1795138448345290000, 12, codes+" h0R")
	chop := g.Hands[0][2].Card.ID
	for p := 1; p < 4; p++ {
		bots[p].Act(g.View(p))
		if !bots[p].s.notes[chop].cm {
			t.Errorf("AI-%d 應把使用者 chop 上的 G5 記成被 Chop Move（紅色是 Tempo Clue Chop Move）", p)
		}
	}
}

func TestL6DelayedPromptFocusDoesNotBlockTCCM(t *testing.T) {
	// 使用者回報 20261124-114454 t10：使用者 slot 1 的「3」大家都記成 W3、等 prompt AI-3 的 W2（delayed play clue），
	// AI-1 用藍色點 slot 2 的 B3。slot 1 本來就會被打出去，不擋 B3 的 prompt，這是沒有價值的 Tempo Clue → Chop Move 使用者的 chop
	g, bots := replayCodes(t, 4, 1795491894051253000, 13, "h3W h03 h31 p4 h1B p1 h3R p1 h21 h0B")
	chop := g.Hands[0][3].Card.ID
	for p := 1; p < 4; p++ {
		bots[p].Act(g.View(p))
		if !bots[p].s.notes[chop].cm {
			t.Errorf("AI-%d 沒把使用者 chop 上的牌記成被 Tempo Clue Chop Move", p)
		}
	}
}

func TestL6RetouchKnownCardNotValuable(t *testing.T) {
	// 使用者回報 20261126-151330 t38：AI-3 的 slot 4 早已被提示成確定的 W3，W1（AI-2）、W2（AI-3 slot 2）都已被提示。
	// 「3」再點它（一起點到垃圾 B3）沒有讓任何牌多打出，不是有價值的 play clue；AI-1 該做別的（棄 chop 上的垃圾 Y2）
	codes := "h1Y h01 h1G h0B p3 p1 p1 d4 p3 h32 h33 p3 p3 p4 h0B p4 p4 h34 d4 h15 p2 d2 p1 p1 d2 d2 h13 p2 p1 p4 d4 h2Y d4 p4 p3 h2W h3W"
	g, bots := replayCodes(t, 4, 1795677210027263000, 13, codes)
	a := bots[1].Act(g.View(1))
	if a.Type == game.ActHint && a.Target == 3 && a.Hint.Kind == game.HintRank && a.Hint.Rank == 3 {
		t.Fatalf("AI-1 不該用「3」再點 AI-3 確定的 W3（%s）", bots[1].Why())
	}
}

// 使用者回報 20261201-163826 t20：AI-1 被白色點到的是 W4（大家記成「W4 或 W5」），AI-3 用白色點 AI-2 被「5」救下的 W5。
// AI-2 從提示就知道自己的是 W5，AI-1 看得到它、早知道自己的是 W4——這個 Tempo Clue 只讓 W5 多打出，是 TCCM。
func TestL6TCCMOtherKnowsViaFocus(t *testing.T) {
	g, bots := replayCodesVariant(t, 4, game.BlackSix, 1796114306505040000, 13, "h31 h2W p4 p1 h12 h0K h0W p4 p3 h25 h0B p3 p3 p1 h1W p2 p3 p3 d3 h2W")
	for p := range 4 {
		bots[p].Observe(g.View(p))
		if n, _ := bots[p].s.note(26); !n.cm {
			t.Errorf("P%d 沒把 AI-2 chop 上的 #26 記成 Chop Move", p)
		}
	}
}

func TestL6TCCMDelayedBehindClued(t *testing.T) {
	// 使用者回報 20261203-114250 t10：t8 AI-3 藍色點 AI-2 的 B2，t9 你藍色點 AI-3 的 B3（焦點）、B4，B3 等 AI-2 的 B2；
	// AI-1 用「4」只補上 B4 的資訊：B3 本來就會打出、不擋 B4 的 prompt，只讓 B4 一張多打出 → Tempo Clue Chop Move，
	// AI-3 的 chop（slot 4 的 G2）被 Chop Move。以前把 B3 當成擋住 prompt 的牌而算成有價值的 Tempo Clue
	codes := "h1W h0B h12 p1 p3 p1 h05 h2B h3B h34"
	g, bots := replayCodesVariant(t, 4, game.BlackSix, 1796269370236400000, 13, codes)
	chop := g.Hands[3][3].Card.ID
	for p, b := range bots {
		b.Observe(g.View(p))
		if !b.s.notes[chop].cm {
			t.Errorf("P%d 沒把 AI-3 的 chop（G2）記成 Chop Moved", p)
		}
	}
}

func TestLockedTempoHolderAlreadyKnows(t *testing.T) {
	// 使用者回報 20261203-143841 t47：AI-3 鎖手（W5、Y5、G4、G5），被「5」點到的兩張共同筆記是「Y5、W5 或 K5」，
	// K5 在 AI-1 手上、AI-3 看得到，他早知道兩張 5 都能打。以前 AI-2 把白色點 W5 算成讓鎖手的人多打一張的 play clue
	codes := "h11 p4 h01 h22 p1 p4 h3K p3 p3 h3G p1 p4 h2Y h02 p3 h1B p1 p3 p3 d3 p3 h3R d4 h0B d3 h2W p1 p2 p4 h0R p4 p1 d4 h22 p2 d2 p4 h0W p4 h1Y p1 d3 p1 d2 h35 p2"
	g, bots := replayCodesVariant(t, 4, game.BlackSix, 1796279921858553000, 13, codes)
	if a := step(t, g, bots); bots[2].Why() == "play clue" {
		t.Errorf("AI-3 早知道兩張 5 都能打，提示不是 play clue：%+v（%s）", a, bots[2].Why())
	}
}

func TestL6TempoBehindSurePlay(t *testing.T) {
	// 使用者回報 20261211-100810 t6：AI-3 slot 1 的「2」是「R2 或 G2」（G2 等 AI-2 被「1」點到、大家都知道能打的牌），
	// AI-1 用紅色點 slot 2 的 R2。slot 1 不管是哪張都一定會被打出，紅色只讓 R2 早一點確定，是 TCCM：大家都 Chop Move AI-3 的 chop
	g, bots := replayCodesVariant(t, 4, game.NoVariant, 1796954890838217000, 14, "h21 h32 p4 h0B p3 h3R")
	chop := g.Hands[3][3].Card.ID
	for p := range 4 {
		bots[p].Observe(g.View(p))
		if !bots[p].s.notes[chop].cm {
			t.Errorf("P%d 沒把 AI-3 chop 上的牌記成 Chop Move", p)
		}
	}
}

func TestL6TempoGiverDropsOwnFinesse(t *testing.T) {
	// 使用者回報 20261215-093442 t11：使用者「2」點 AI-3 的 Y2（焦點）、B2，AI-2 以為 slot 1 還可能是「G2，finesse 我的 G1」，
	// 藍色點 slot 3 被算成有價值的 play clue。AI-2 給提示就不盲打，那個讀法不成立，slot 1 一定會被打出，藍色是 TCCM
	g, bots := replayCodesVariant(t, 4, game.NoVariant, 1797298482029273000, 14, "h11 p4 h1R p1 h2W p4 p4 h15 h32 p3")
	a := step(t, g, bots)
	if a.Type != game.ActHint || a.Target != 3 || !strings.HasPrefix(bots[2].Why(), "Tempo Clue Chop Move") {
		t.Errorf("AI-2 應該給 AI-3 Tempo Clue Chop Move：%+v（%s）", a, bots[2].Why())
	}
}
