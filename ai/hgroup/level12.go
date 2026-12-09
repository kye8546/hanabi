package hgroup

import (
	"slices"

	"hanabi/game"
)

// Level 12 Context（原文 docs/level-12.mdx）。
// Assuming Asymmetric Information、Duplication Responsibility（所有等級都用，見 save.go 的 saveIsOthersJob）、
// Selfish Clue / Selfish Finesse（一般的 delayed play clue / Reverse Finesse 已經讀得懂）、Ego Clue（AI 本來就先打確定的牌）
// 不需要另外的程式；這裡是改變提示意思的兩種 Context Clue。

// earlyEndRec：結束 Early Game 的那次棄牌。
type earlyEndRec struct {
	player int // 棄牌的人
	hints  int // 棄牌前的提示數
}

// focusInverted：Level 12 Focus Inversion。點到 chop 和其他新牌的提示，照提示本身的資訊（含之前的負向資訊）chop 不可能是
// 不用盲打就能打的牌（直接或 prompt）時，焦點改成最左邊的新牌（原文：「the clue is meant to be a Play Clue
// on the leftmost card instead of the chop card」；Bob 的 chop 有「不是 1」的負向資訊，藍色點到 slot 1 與 chop → slot 1 是 b1）。
// chop 要靠 finesse 才接得上的解讀不擋：原文說數字提示的 Self-Finesse 優先於 Focus Inversion「is a specific case where Occam's
// Razor does not apply」，其他情況照 Occam's Razor，要盲打的解讀輸給不用盲打的。這也是必要的——給提示者與接收者之間的人
// 看不到自己的牌，排除不了 chop 是「finesse 我」的解讀，以前只擋掉接收者的 Self-Finesse 時，他們常照它盲打而打錯
// （3000 局 3–5 人局閃電多一倍）。所以最左邊那張也要有不用盲打的解讀才反轉。
// chop 可能是 save clue 不擋（原文只看 chop 能不能打；反轉後 chop 照樣被點到、保住了。使用者回報 20261203-094255 t45：
// 紅色點到 AI-3 slot 1 的 R2 與 chop 上的 R4，chop 不可能是 R2，但 R3 棄過一張、chop 可能是要救的 R3，以前因此不反轉，
// AI-1 以為要 finesse 自己的 R2、R3 而盲打錯）。
// 數字提示要接收者 Self-Finesse 的解讀照樣優先（原文：「Self-Finesses with color are nonsensical」，數字的很常見）。
// 只看提示本身的資訊（explicit），不看接收者私下推出的筆記：原文 Assuming Asymmetric Information——不預設別人有不對稱的資訊。
func (s *state) focusInverted(giver, R int, h game.Hint, it *interp, fresh []int) bool {
	if !s.knows(lvFocusInversion) || !it.chopFocus || it.anySave || len(fresh) < 2 {
		return false
	}
	blind := func(c cand) bool { return slices.ContainsFunc(c.deps, func(d dep) bool { return d.finesse }) }
	selfFin := func(c cand) bool {
		return slices.ContainsFunc(c.deps, func(d dep) bool { return d.player == R && d.finesse })
	}
	// 旁觀者看不到自己的 finesse position，接收者看得到：模擬接收者的讀法時假設我那張不是要的牌（多半如此），
	// finesse 照接收者的找法落到別人或他自己（Self-Finesse）。否則旁觀者以為「可能是 finesse 我」，和接收者、給提示者的
	// 判斷不一致（自我對局 Rainbow 5 人局 seed 523 t13：「3」點到 P4 的 R3 與 chop 上的 Y3，P4 看得到大家的 finesse
	// position 都不是 G2 / B2 / W2，chop 的 G3 / B3 / W3 只能是 Self-Finesse、不反轉；P0、P1、P3 卻反轉成 R3，之後連鎖三閃電）
	if s.me != R && s.me != giver {
		defer s.saveSim()()
		s.skipFinesse = append(slices.Clone(s.skipFinesse), s.me)
	}
	base := it.explicit[it.focus]
	for _, c := range s.playCands(R, giver, R, it.focus, base) {
		if !blind(c) || h.Kind == game.HintRank && selfFin(c) {
			return false
		}
	}
	left := fresh[0]
	return slices.ContainsFunc(s.playCands(R, giver, R, left, it.explicit[left]), func(c cand) bool { return !blind(c) })
}

// stale1s：Level 12 The Stale 1's Clue。有人棄牌結束 Early Game（還有提示可給，表示沒有該給的 play / save clue——
// Early Game 必須先給完），下一位緊接著用「1」點到另一位的兩張以上的新 1：都是好的話棄牌的人必須先給，所以其中有壞的。
// 照慣例是最舊（最右邊）的那張（原文：「the oldest (rightmost) 1 is bad, because that would be the one that she
// would ordinarily play first」），回傳它與照 Level 3 順序扣掉它之後的第一張（新的焦點）。棄牌的人就是接收者時他看不到自己的牌，不這樣推論。
func (s *state) stale1s(giver, R int, h game.Hint, it *interp, fresh []int) (bad, next int, ok bool) {
	e := s.earlyEnd
	if !s.knows(lvStale1s) || e == nil || e.player == R || e.hints <= 0 || h.Kind != game.HintRank || h.Rank != 1 || len(fresh) < 2 {
		return -1, -1, false
	}
	// 壞的是最舊（最右邊）的那張，照原文字面；點到新抽的 1 時它不是照 Fresh 1's 順序會先打的那張
	// （使用者回報 20261209-174635 t15：使用者「1」點 AI-2 slot 1 新抽的 G1 與 slot 3 起手的 Y1（Y1 已打出），
	// 以前照順序把 slot 1 當成壞的，焦點變成 slot 3，AI-2 打錯 Y1）。
	h0 := s.hands[R]
	bad = slices.MaxFunc(fresh, func(a, b int) int { return slices.Index(h0, a) - slices.Index(h0, b) })
	for _, id := range s.onesOrder(R, fresh) {
		if id != bad {
			return bad, id, true
		}
	}
	return -1, -1, false
}

// onesOrder：Level 3 Playing Multiple 1's 的順序——chop > 新抽的 1 由左而右 > 起手牌的 1 由右而左。
func (s *state) onesOrder(R int, ids []int) []int {
	chop := s.chop(R)
	var out, start []int
	if slices.Contains(ids, chop) {
		out = append(out, chop)
	}
	for _, id := range ids {
		switch {
		case id == chop:
		case s.fresh(id):
			out = append(out, id)
		default:
			start = append(start, id)
		}
	}
	slices.Reverse(start)
	return append(out, start...)
}
