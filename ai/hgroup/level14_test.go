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
