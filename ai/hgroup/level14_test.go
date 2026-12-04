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
