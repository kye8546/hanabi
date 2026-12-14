package hgroup

import (
	"testing"

	"hanabi/game"
)

// Level 14（Trash Moves）的範例情境，取自 H-Group 原文 level-14.mdx。
// 座位 0 = Alice、1 = Bob、2 = Cathy、3 = Donald；手牌字串由左（slot 1）到右（chop）。3 人局是 5 張手牌。

func TestL14TrashOrderChopMove(t *testing.T) {
	// The Trash Order Chop Move：所有 1 都已打出，Alice 被「1」點到的兩張（slot 2、3）大家都知道是垃圾，
	// 照 Known-Trash Discard Order 該棄 slot 2；她跳過它、棄 slot 3 → 下一位 Bob Chop Move 他的 chop。
	// Lv13 沒有這個慣例：只是棄已知垃圾
	for _, lv := range []int{13, 14} {
		g, bots := scenario6(t, lv, "r1 y1 g1 b1 w1", "b4 y1 g1 b4 g4", "y3 g3 b3 w3 r4", "y4 g4 b4 w4 r3")
		g.Hints = 4
		known(t, g, bots, 0, 1, "y1")
		known(t, g, bots, 0, 2, "g1")
		chop := g.Hands[1][4].Card.ID
		force(t, g, game.Discard(2))
		for p := range 3 {
			bots[p].Observe(g.View(p))
			if got := bots[p].s.notes[chop].cm; got != (lv >= 14) {
				t.Errorf("Lv%d：座位 %d 把 Bob 的 chop 記成 Chop Moved = %v", lv, p, got)
			}
		}
	}
}

func TestL14ShoutDiscardOrderChopMove(t *testing.T) {
	// The Shout Discard Order Chop Move（原文的例子）：Alice slot 1 是大家都知道能打的 r2，slot 2、3 是已知垃圾。
	// 棄 slot 2 是對 Bob 的 Shout Discard；棄 slot 3 跳過一張，叫的是 Cathy（Bob 不必 Chop Move、也不被叫）
	for _, tc := range []struct {
		slot     int
		bob, cat bool
	}{{1, true, false}, {2, false, true}} {
		g, bots := scenario6(t, 14, "r1 y1 g1 b1 w1", "r2 y1 g1 b4 g4", "y3 g3 b3 w3 r4", "y4 g4 b4 w4 r3")
		g.Hints = 4
		known(t, g, bots, 0, 0, "r2")
		known(t, g, bots, 0, 1, "y1")
		known(t, g, bots, 0, 2, "g1")
		bob, cathy := g.Hands[1][4].Card.ID, g.Hands[2][4].Card.ID
		force(t, g, game.Discard(tc.slot))
		for p := range 3 {
			bots[p].Observe(g.View(p))
			// 一般的 Shout Discard 在 Bob 行動後才 Chop Move（Level 7 resolveScream），這裡只檢查 Shout OCM 不動他的 chop
			if got := bots[p].s.notes[bob].cm; got && !tc.bob {
				t.Errorf("棄 slot %d：座位 %d 把 Bob 的 chop 記成 Chop Moved = %v", tc.slot+1, p, got)
			}
			if got := bots[p].s.notes[cathy].cm; got != tc.cat {
				t.Errorf("棄 slot %d：座位 %d 把 Cathy 的 chop 記成 Chop Moved = %v", tc.slot+1, p, got)
			}
			if got := bots[p].s.screamed(1); got != tc.bob {
				t.Errorf("棄 slot %d：座位 %d 認為 Bob 被 Shout 叫到 = %v", tc.slot+1, p, got)
			}
		}
	}
}

func TestL14GiveTrashOrderChopMove(t *testing.T) {
	// Alice 有兩張已知垃圾，Bob 沒牌可打、chop 上是 critical 的 r5：Lv14 跳過 slot 2、棄 slot 3 保護它（不花提示），
	// Lv13 只能用提示救
	for _, lv := range []int{13, 14} {
		g, bots := scenario6(t, lv, "r1 y1 g1 b1 w1", "b4 y1 g1 b4 g4", "y3 g3 b3 w4 r5", "y4 g4 b4 w4 r3")
		g.Hints = 4
		known(t, g, bots, 0, 1, "y1")
		known(t, g, bots, 0, 2, "g1")
		a := step(t, g, bots)
		if got := a == game.Discard(2); got != (lv >= 14) {
			t.Errorf("Lv%d：Alice 做 Trash Order Chop Move = %v（%+v，%s）", lv, got, a, bots[0].Why())
		}
	}
}

func TestL14TrashPush(t *testing.T) {
	// 原文 The Trash Push：所有 1 都已打出，Bob 沒有被提示的牌，Alice「1」只點到他 chop（slot 5）上的垃圾 1：
	// 新的 chop（slot 4）被推出來，Bob 盲打出 r2。Lv13 沒有這個慣例：Bob 不盲打
	for _, lv := range []int{13, 14} {
		g, bots := scenario6(t, lv, "r1 y1 g1 b1 w1", "y4 g4 b4 w4 y3", "b3 w3 g3 r2 g1", "y4 g4 b4 w4 r4")
		g.Hints = 5
		force(t, g, game.HintRankTo(1, 1))
		a := step(t, g, bots)
		if got := a == game.Play(3); got != (lv >= 14) {
			t.Errorf("Lv%d：Bob 盲打 slot 4 = %v（%+v，%s）", lv, got, a, bots[1].Why())
		}
		if lv >= 14 && g.Fireworks[game.Red] != 2 {
			t.Errorf("Lv%d：r2 應打出", lv)
		}
	}
}

func TestL14TrashPushFinesse(t *testing.T) {
	// The Trash Push Finesse：Alice「1」只點到 Cathy chop 上的垃圾 1，被推出來的 slot 4 是差一張的 r3——
	// 中間的 Bob 看得到，盲打出 finesse position 的 r2，Cathy 接著盲打出 r3
	g, bots := scenario6(t, 14, "r1 y1 g1 b1 w1", "y4 g4 b4 w4 y3", "r2 w4 y4 b4 g4", "b3 w3 g3 r3 g1")
	g.Hints = 5
	force(t, g, game.HintRankTo(2, 1))
	if a := step(t, g, bots); a != game.Play(0) || g.Fireworks[game.Red] != 2 {
		t.Fatalf("Bob 應盲打出 r2，卻做了 %+v（%s）", a, bots[1].Why())
	}
	if a := step(t, g, bots); a != game.Play(3) || g.Fireworks[game.Red] != 3 {
		t.Fatalf("Cathy 應盲打出 r3，卻做了 %+v（%s）", a, bots[2].Why())
	}
}

func TestL14TrashPushReverseIsNot(t *testing.T) {
	// Trash Push Prompt / Finesse 不能反過來：被推出來的 r3 要 Bob 之後的 Cathy 盲打 r2 才接得上——Alice 不這樣給。
	// （Bob 看不到自己的牌，收到這種提示只會以為被推出的是能打的牌）
	g, bots := scenario6(t, 14, "r1 y1 g1 b1 w1", "y4 g4 b4 w4 y3", "b3 w3 g3 r3 g1", "r2 w4 y4 b4 g4")
	g.Hints = 5
	if a := step(t, g, bots); a == game.HintRankTo(1, 1) {
		t.Fatalf("Alice 不該用「1」推出要靠後面的人接上的 r3（%s）", bots[0].Why())
	}
}

func TestL14GiveTrashPush(t *testing.T) {
	// 原文：「Sometimes, a Trash Push is the only way to get a card played that is sitting between two other annoying cards」——
	// Bob 的 r2 在 slot 4，chop 上是垃圾 g1：Alice 用「1」推出 r2
	// 其他 2 都已打出：「2」會點到 slot 2 的垃圾 y2 當焦點；紅色會點到 slot 3 的 r4 當焦點
	g, bots := scenario6(t, 14, "r1 y2 g2 b2 w2", "y4 g4 b4 w4 y4", "b4 y2 r4 r2 g1", "y4 g4 b4 w4 g4")
	g.Hints = 5
	if a := step(t, g, bots); a != game.HintRankTo(1, 1) {
		t.Fatalf("Alice 應用「1」做 Trash Push，卻做了 %+v（%s）", a, bots[0].Why())
	}
	if a := step(t, g, bots); a != game.Play(3) {
		t.Fatalf("Bob 應盲打出 slot 4 的 r2，卻做了 %+v（%s）", a, bots[1].Why())
	}
}

func TestL14TrashPushNotInStall(t *testing.T) {
	// 提示滿 8 時（Stall Table 嚴重度 4）只點到 chop 上垃圾的提示是拖延，不是 Trash Push：Cathy 不盲打 slot 4
	g, bots := scenario6(t, 14, "r1 y1 g1 b1 w1", "y4 g4 b4 w4 y3", "b4 w4 y4 b4 w4", "b3 w3 g3 r2 g1")
	g.Hints = 7
	force(t, g, game.Discard(3))       // Alice：提示回到 8
	force(t, g, game.HintRankTo(2, 1)) // Bob 拖延
	if a := step(t, g, bots); a == game.Play(3) {
		t.Fatalf("提示滿 8 的拖延提示不是 Trash Push，Cathy 不該盲打（%s）", bots[2].Why())
	}
}

func TestL14TrashPushDelayedIsNot(t *testing.T) {
	// 被推出來的牌要在接收者輪到時就能打：r2 已在 Cathy 手上被提示（她之後才會打），推出 Bob 的 r3 不行
	g, bots := scenario6(t, 14, "r1 y1 g1 b1 w1", "y4 g4 b4 w4 y3", "b3 w3 g3 r3 g1", "w4 r2 y4 b4 g4")
	g.Hints = 5
	known(t, g, bots, 2, 1, "r2")
	if a := step(t, g, bots); a == game.HintRankTo(1, 1) {
		t.Fatalf("Alice 不該用「1」推出還要等 Cathy 的 r3（%s）", bots[0].Why())
	}
}

// trashChecks：座位 R 的 slots 這幾張被大家記成垃圾、cm 這幾張被 Chop Move（每位 bot 先 Observe）。
func trashChecks(t *testing.T, g *game.Game, bots []*Bot, lv, R int, bad, cm []int) {
	t.Helper()
	for p := range bots {
		bots[p].Observe(g.View(p))
		for _, sl := range bad {
			if got := bots[p].s.notes[g.Hands[R][sl].Card.ID].bad; got != (lv >= 14) {
				t.Errorf("Lv%d：座位 %d 把座位 %d 的 slot %d 記成垃圾 = %v", lv, p, R, sl+1, got)
			}
		}
		for _, sl := range cm {
			if got := bots[p].s.notes[g.Hands[R][sl].Card.ID].cm; got != (lv >= 14) {
				t.Errorf("Lv%d：座位 %d 把座位 %d 的 slot %d 記成 Chop Moved = %v", lv, p, R, sl+1, got)
			}
		}
	}
}

func TestL14TrashFinesse(t *testing.T) {
	// 原文 The Trash Finesse：除了 r1、y1 以外的 1 都已打出，Alice「1」點到 Donald 的 b1（他會讀成 r1 或 y1）。
	// Bob 看得到 Cathy 的 finesse position 是 r1，不動；Cathy 盲打出 r1；Donald 的 1 是垃圾，slot 3、4 被 Chop Move。
	// Lv13 沒有這個慣例：Cathy 不盲打
	for _, lv := range []int{13, 14} {
		g, bots := scenario6(t, lv, "g1 b1 w1", "g4 y4 b4 w4", "g3 y3 b3 w3", "r1 g4 b4 y4", "y4 b1 g4 w4")
		g.Hints = 5
		force(t, g, game.HintRankTo(3, 1))
		if a := step(t, g, bots); a.Type == game.ActPlay {
			t.Fatalf("Lv%d：Bob 不該盲打（%+v，%s）", lv, a, bots[1].Why())
		}
		a := step(t, g, bots)
		if got := a == game.Play(0) && g.Fireworks[game.Red] == 1; got != (lv >= 14) {
			t.Fatalf("Lv%d：Cathy 盲打出 r1 = %v（%+v，%s）", lv, got, a, bots[2].Why())
		}
		if lv < 14 {
			continue
		}
		trashChecks(t, g, bots, lv, 3, []int{1}, []int{2, 3})
		if a := step(t, g, bots); a == game.Play(1) {
			t.Errorf("Donald 的 1 是垃圾，不該打出（%s）", bots[3].Why())
		}
	}
}

func TestL14TrashFinesseTwoCards(t *testing.T) {
	// 原文：Trash Finesse 點到的新牌全是垃圾，而且只承諾一張。只剩 r1、b1，「1」點到 Donald 的兩張 g1（他讀成 r1、b1），
	// Cathy 的 finesse position 是 r1：Bob 不必盲打 b1；Cathy 盲打出 r1 後 Donald 的兩張都是垃圾，slot 3、4 被 Chop Move
	g, bots := scenario6(t, 14, "y1 g1 w1", "g4 y4 b4 w4", "b1 y3 g3 w3", "r1 g4 b4 y4", "g1 g1 y4 w4")
	g.Hints = 5
	force(t, g, game.HintRankTo(3, 1))
	if a := step(t, g, bots); a.Type == game.ActPlay {
		t.Fatalf("Bob 不該盲打（%+v，%s）", a, bots[1].Why())
	}
	if a := step(t, g, bots); a != game.Play(0) || g.Fireworks[game.Red] != 1 {
		t.Fatalf("Cathy 應盲打出 r1，卻做了 %+v（%s）", a, bots[2].Why())
	}
	trashChecks(t, g, bots, 14, 3, []int{0, 1}, []int{2, 3})
}

func TestL14TrashBluff(t *testing.T) {
	// 原文 The Trash Bluff：除了 r2 以外的 2 都已打出，Alice「2」點到 Cathy 的 b2（焦點，她讀成 r2）與 g2。
	// Bob 坐在 Bluff Seat，盲打 finesse position 以為是 r2，打出的是 b3：接不上、又沒有一般 Bluff 的目標——
	// Trash Bluff，Cathy 的兩張 2 都是垃圾，slot 5 被 Chop Move
	for _, lv := range []int{13, 14} {
		g, bots := scenario6(t, lv, "r1 y2 g2 b2 w2", "y4 g4 b4 w4 y4", "b3 g4 w4 y4 b4", "w4 b2 y4 g2 g4")
		g.Hints = 5
		force(t, g, game.HintRankTo(2, 2))
		a := step(t, g, bots)
		if got := a == game.Play(0) && g.Fireworks[game.Blue] == 3; got != (lv >= 14) {
			t.Fatalf("Lv%d：Bob 盲打出 b3 = %v（%+v，%s）", lv, got, a, bots[1].Why())
		}
		if lv < 14 {
			continue
		}
		trashChecks(t, g, bots, lv, 2, []int{1, 3}, []int{4})
		if a := step(t, g, bots); a.Type == game.ActPlay {
			t.Errorf("Cathy 的 2 是垃圾，不該打出（%+v，%s）", a, bots[2].Why())
		}
	}
}

func TestL14TrashFinesseEarlierPlayer(t *testing.T) {
	// 同 TestL14TrashFinesse，但 r1 在 Bob 的 finesse position、Cathy 沒有：Cathy 看不到自己的牌、先記成自己要盲打，
	// Bob 盲打出 r1 後就作廢，她不再盲打
	g, bots := scenario6(t, 14, "g1 b1 w1", "g4 y4 b4 w4", "r1 y3 g3 w3", "g3 y4 b4 y4", "y4 b1 g4 w4")
	g.Hints = 5
	force(t, g, game.HintRankTo(3, 1))
	if a := step(t, g, bots); a != game.Play(0) || g.Fireworks[game.Red] != 1 {
		t.Fatalf("Bob 應盲打出 r1，卻做了 %+v（%s）", a, bots[1].Why())
	}
	if a := step(t, g, bots); a.Type == game.ActPlay {
		t.Fatalf("Cathy 不該盲打（%+v，%s）", a, bots[2].Why())
	}
	trashChecks(t, g, bots, 14, 3, []int{1}, []int{2, 3})
}

func TestL14ReverseTrashFinesse(t *testing.T) {
	// 原文 The Reverse Trash Finesse：除了 r2 以外的 2 都已打出，Alice「2」點到 Bob 的 g2（他讀成 r2），Bob 看到 Cathy 的
	// finesse position 是 r2，立刻棄掉那張 2；是 g2，Cathy 盲打出 r2，Bob 的 slot 2–5 被 Chop Move。
	// 另一種情況是 Bob 的 2 真的是 r2：一樣棄掉（Gentleman's Discard），Cathy 照樣盲打、Bob 的牌照樣 Chop Move
	// （The Forced Gentleman's Discard Chop Move）。Lv13 沒有這個慣例：Bob 直接打出
	for _, bob := range []string{"g2", "r2"} {
		for _, lv := range []int{13, 14} {
			g, bots := scenario6(t, lv, "r1 y2 g2 b2 w2", "y4 g4 b4 w4 r4", bob+" y4 g3 b3 w3", "r2 y4 b4 g4 w4")
			g.Hints = 5
			force(t, g, game.HintRankTo(1, 2))
			a := step(t, g, bots)
			if got := a == game.Discard(0); got != (lv >= 14) {
				t.Fatalf("Bob 的 %s，Lv%d：棄掉那張 2 = %v（%+v，%s）", bob, lv, got, a, bots[1].Why())
			}
			if lv < 14 {
				continue
			}
			if a := step(t, g, bots); a != game.Play(0) || g.Fireworks[game.Red] != 2 {
				t.Fatalf("Bob 的 %s：Cathy 應盲打出 r2，卻做了 %+v（%s）", bob, a, bots[2].Why())
			}
			for p := range bots {
				bots[p].Observe(g.View(p))
				for sl := 1; sl < 5; sl++ {
					if !bots[p].s.notes[g.Hands[1][sl].Card.ID].cm {
						t.Errorf("Bob 的 %s：座位 %d 沒把 Bob 的 slot %d 記成 Chop Moved", bob, p, sl+1)
					}
				}
			}
		}
	}
}

func TestL14ReverseTrashNeedsGentleman(t *testing.T) {
	// 原文：Reverse Trash Finesse 必須含有可能的 Gentleman's Discard。r2 已棄一張、另一張在 Cathy 的 slot 2：
	// Bob 知道自己的 2 是垃圾（不打它）；他棄掉它後 Cathy 不盲打（critical 的 r2 不能被 Gentleman's Discard）
	g, bots := scenario6(t, 14, "r1 y2 g2 b2 w2", "y4 g4 b4 w4 r4", "g2 y4 g3 b3 w3", "y4 r2 b4 g4 w4")
	g.Discards = append(g.Discards, card(t, "r2"))
	g.Hints = 5
	force(t, g, game.HintRankTo(1, 2))
	bots[1].Observe(g.View(1))
	if a := bots[1].Act(g.View(1)); a == game.Play(0) {
		t.Fatalf("Bob 不該打出那張 2（%s）", bots[1].Why())
	}
	force(t, g, game.Discard(0))
	if a := step(t, g, bots); a.Type == game.ActPlay {
		t.Fatalf("Cathy 不該盲打（%+v，%s）", a, bots[2].Why())
	}
}

func TestL14GiveNoReverseTrash(t *testing.T) {
	// 給提示的一方：Cathy 的 finesse position 也是 r2 時，不提示 Bob 的 r2（他會讀成可能是 Reverse Trash Finesse 而棄掉）
	g, bots := scenario6(t, 14, "r1 y2 g2 b2 w2", "y4 g4 b4 w4 y4", "r2 y4 g3 b3 w3", "r2 y4 b4 g4 w4")
	g.Hints = 5
	if a := step(t, g, bots); a == game.HintRankTo(1, 2) || a == game.HintColorTo(1, game.Red) {
		t.Fatalf("Alice 不該提示 Bob 的 r2（%+v，%s）", a, bots[0].Why())
	}
}

// 使用者回報 20261209-100752 t7：使用者「1」點 AI-2 的 R1，AI-3 的 finesse position 也是 R1，AI-2 棄掉焦點
// （Reverse Trash Finesse / Gentleman's Discard）。AI-3 被「1」點到的兩張合起來是 G1、W1，AI-2 看得到，只會讀成 R1；
// AI-3 以前以為 AI-2 也可能讀成 G1 / W1，不接這張 R1，t24 把它當 R2 盲打錯。
func TestL14ReverseTrashSeesMyCluedPair(t *testing.T) {
	g, bots := replayCodesVariant(t, 4, game.NoVariant, 1796782072679034000, 14, "h31 h2Y p1 p1 h21 h2W d1")
	a := step(t, g, bots)
	if a.Type != game.ActPlay || a.Slot != 0 {
		t.Fatalf("AI-3 該盲打 finesse position 上的 R1：%+v（%s）", a, bots[3].Why())
	}
}

func TestL14TrashPushDuplicateOfReadClue(t *testing.T) {
	// 使用者回報 20261211-150611 t37：其他 3 都打出了，只剩 W3——AI-1 被白色點到的牌是那個 play clue 唯一的直接解讀 W3，
	// 大家照 Good Touch 都記成 W3。使用者用「3」點 AI-3 chop 上的 Y3 就是點 chop 上的垃圾：Trash Push，
	// AI-3 要盲打新的 chop（slot 3 的 Y4）。以前只認提示本身確定是 W3 的牌，AI-3 不當成垃圾，t40 棄掉 Y3
	g, bots := replayCodes(t, 4, 1796972771952896000, 14, "h31 h32 h1Y p4 h25 p3 h03 p4 p2 h0W h3R p1 h1R p2 d4 p4 h2B p1 p1 p4 p1 d4 h0R d4 p3 h2G p1 d4 p4 d4 h1W h14 d3 h2W p1 d4 h33 p3 p4")
	if a := bots[3].Act(g.View(3)); a != game.Play(2) {
		t.Errorf("AI-3 應盲打被推出來的 slot 3（Trash Push），卻做了 %+v（%s）", a, bots[3].Why())
	}
}

func TestL14TrashPushOfFinessedCardIsWorthless(t *testing.T) {
	// 使用者回報 20261214-142752 t20：t16 AI-3 的黃色點 AI-2 的 Y4、prompt AI-1 的 Y2、finesse AI-1 的 Y3，AI-1 已打出 Y2、
	// 下一手就會盲打 Y3。AI-3 以前用最後一個提示「1」點 AI-1 chop 上的垃圾 Y1 做 Trash Push，推出的正是那張 Y3，算成多打一張
	g, bots := replayCodes(t, 4, 1797229672549608000, 14, "h2G p1 h01 h12 p2 p2 h15 h1G p3 h22 p4 h2R d4 p2 p1 h2Y d4 p3 h01")
	if a := bots[3].Act(g.View(3)); a == game.HintRankTo(1, 1) {
		t.Errorf("AI-3 不該用「1」Trash Push AI-1 本來就會盲打的 Y3（%s）", bots[3].Why())
	}
}
