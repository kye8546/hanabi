// Level 14（docs/level-14.mdx）：Trash Moves——Trash Order Chop Move、Shout Discard Order Chop Move。

package hgroup

import (
	"slices"

	"hanabi/game"
)

const tocmWhy = "Trash Order Chop Move：跳過左邊的已知垃圾、棄別張，保護後面玩家 chop 上必須保留的牌"

// trashOrderTarget（Level 14 The Trash Order Chop Move / The Shout Discard Order Chop Move）：P 棄掉大家都知道沒用的
// 已提示牌 id，左邊跳過了 k 張大家都知道沒用的牌（Known-Trash Discard Order：該棄最左邊那張）：
//   - 手上沒有大家都知道能打的牌：Trash Order Chop Move，後面第 k 位 Chop Move（和 Order Chop Move 一樣）；
//   - 有：棄最左邊那張本來就是下一位的 Shout Discard（Level 7），每跳過一張再往後一位——Shout Discard Order Chop Move，
//     後面第 k+1 位 Chop Move。
//
// 原文：「a player is not necessarily trying to perform a Trash Order Chop Move if the two trash cards have different kinds
// of clues on them」——跳過的牌和棄掉的牌被不同的提示點到時不算（棄哪一張可能是在表示別的事）。
// Level 8 終局不 Chop Move。沒有則回傳 -1。
func (s *state) trashOrderTarget(P, id int) int {
	if !s.knows(lvTrashOrder) || s.endGame() || !s.screamTrash(id) {
		return -1
	}
	n := s.notes[id]
	k := 0
	for _, o := range s.hands[P] {
		if o == id {
			break
		}
		if s.screamTrash(o) {
			if s.notes[o].hinted != n.hinted {
				return -1
			}
			k++
		}
	}
	if k == 0 {
		return -1
	}
	if s.publicPlayable(P, id) {
		k++
	}
	if k >= s.n {
		return -1
	}
	return (P + k) % s.n
}

// trashSkipped：P 棄掉 id 時跳過了左邊大家都知道沒用的牌（不論算不算 Trash Order Chop Move）。
func (s *state) trashSkipped(P, id int) bool {
	i := slices.Index(s.hands[P], id)
	return i > 0 && slices.ContainsFunc(s.hands[P][:i], s.screamTrash)
}

// trashOrderChopMove：選一張要棄的已知垃圾，讓 Trash Order Chop Move（或 Shout Discard Order Chop Move）保護後面某位 chop 上
// 必須保留的牌（不花提示，還換回一個）。target < 0 時不限對象；只看 only 這位時 only ≥ 0。
// 優先保護沒牌可打（快要棄牌）、又比較近的人。回傳要棄的位置與被保護的玩家；沒有則回傳 -1, -1。
func (s *state) trashOrderChopMove(only int) (slot, target int) {
	slot, target = -1, -1
	if !s.knows(lvTrashOrder) || s.hints >= game.MaxHints {
		return
	}
	bestScore := 0
	for i, id := range s.hands[s.me] {
		p := s.trashOrderTarget(s.me, id)
		if p < 0 || only >= 0 && p != only {
			continue
		}
		chop := s.publicChop(p, nil)
		if chop < 0 || chop != s.chop(p) || !s.needsSave(p, chop) {
			continue
		}
		score := 10*s.saveWeight(chop) - (p-s.me+s.n)%s.n
		if !s.willPlay(p) {
			score += 100
		}
		if score > bestScore {
			slot, target, bestScore = i, p, score
		}
	}
	return slot, target
}

// notTrashOrder：這次棄牌會被當成 Trash Order Chop Move，我卻不是要救人（理由不是 tocmWhy）：改棄最左邊的已知垃圾。
func (s *state) notTrashOrder(a game.Action, why string) game.Action {
	if a.Type != game.ActDiscard || why == tocmWhy || s.trashOrderTarget(s.me, s.hands[s.me][a.Slot]) < 0 {
		return a
	}
	if slot := s.myTrashSlot(); slot >= 0 {
		return game.Discard(slot)
	}
	return a
}

// pushDeps（Level 14 Trash Push Prompt / Trash Push Finesse）：被推出來的牌 t 在接收者輪到時就能打——中間缺的每一張
// 都由給提示者與接收者之間的人當連接牌打出（「cannot be in reverse ... must fully resolve by the time the clued player
// gets a turn」）。別處已被拿到、持有者自己會打的牌不算（不一定在接收者之前打出；自我對局 3 人局 seed 33：R2 在
// 後面的人手上已被提示，被推出來的 R3 被當成 delayed 的讀法，接收者盲打錯）。
func (s *state) pushDeps(giver, R int, t ident, deps []dep) bool {
	for _, d := range deps {
		if !s.between(giver, R, d.player) {
			return false
		}
	}
	for r := s.stacks[t.color()] + 1; r < t.rank(); r++ {
		if !slices.ContainsFunc(deps, func(d dep) bool { return d.id == identOf(t.color(), r) }) {
			return false
		}
	}
	return true
}

// between：照座位順序，p 在 a 之後、b 之前（不含兩端）。
func (s *state) between(a, b, p int) bool {
	dp, db := (p-a+s.n)%s.n, (b-a+s.n)%s.n
	return dp > 0 && dp < db
}

// stallClue：giver 這一手是 Stall Table 嚴重度 2 以上的拖延情況（提示滿 8、鎖手、Double Discard Situation 或被 Scream 叫到），
// 他給的提示照拖延解讀。
func (s *state) stallClue(giver int) bool {
	return s.knows(lvStall) && s.stallSeverity(giver) >= 2 && s.stallValid(giver)
}
