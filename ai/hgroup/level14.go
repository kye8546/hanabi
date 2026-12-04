// Level 14（docs/level-14.mdx）：Trash Moves——Trash Order Chop Move、Shout Discard Order Chop Move、Trash Push、
// Trash Finesse / Trash Bluff。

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

// directReadings（Level 14 Trash Finesse / Reverse Trash Finesse）：rec 的接收者會把焦點直接當成的牌面——每種解讀都是
// 現在就能打、不需要連接牌的 play clue（他輪到時就會打出）。有任何要連接牌或 save 的解讀時回傳 0。
func (s *state) directReadings(rec *clueRec) idSet {
	if rec.push || rec.bluff || rec.anySave || len(rec.cands) == 0 || !slices.Contains(rec.fresh, rec.focus) {
		return 0
	}
	var u idSet
	for _, c := range rec.cands {
		if c.save || len(c.deps) > 0 || !s.playableNow(c.id) {
			return 0
		}
		u |= setOf(c.id)
	}
	return u
}

// trashFinesseMe（Level 14 The Trash Finesse，提示當下、我看得到焦點時）：焦點是給提示者知道的垃圾，接收者卻會把它當成
// X 裡的某張直接打出（directReadings）——給提示者是要給提示者與接收者之間、finesse position 上有 X 的那個人盲打它。
// 我在中間、我之後到接收者之前沒看到別人的 finesse position 是 X 的牌，就是我：把我的 finesse position 記成要盲打的 X。
// 只承諾一張（原文：Double Trash Finesses are explicitly disallowed；兩張 1 的例子：Bob 看到 Cathy 有 r1 就夠了，
// 不必盲打 b1）——所以只看我之後的人：我之前的人看得到我的也會讓給我；他看不到我的、先盲打出來的話，
// applyTrashFinesse 撤掉我這邊的筆記。
func (s *state) trashFinesseMe(rec *clueRec, it interp) {
	giver, R := rec.giver, rec.target
	if !s.knows(lvTrashFinesse) || !it.hasTruth || !s.between(giver, R, s.me) ||
		!(s.trash(it.truth) || s.seenGotten(giver, it.truth, rec.focus)) {
		return
	}
	X := s.directReadings(rec)
	if X == 0 || X.has(it.truth) || slices.ContainsFunc(X.list(), s.maybeMine) {
		// 我手上被拿到的牌可能是 X 的某張：給提示者和接收者都看得到它，接收者可能知道焦點不是那張——多半只是拖延
		// （自我對局 4 人局 seed 16 t55：終局拖延用藍色點到 P0 的垃圾 B3，B5 在我手上已被提示，我看不到，以為 P0 會讀成 B5）
		return
	}
	for q := range s.n {
		if !s.between(s.me, R, q) {
			continue
		}
		if fp := s.finessePos(q); fp >= 0 {
			if t, ok := s.see(s.me, fp); ok && X.has(t) {
				return // 是他
			}
		}
	}
	fp := s.finessePos(s.me)
	if fp < 0 || s.myPoss(fp)&X == 0 {
		return
	}
	n := s.notes[fp]
	n.poss &= X
	s.got(fp, giver)
	n.finessed, n.finRec, n.willPlay = true, rec, true
	rec.changed = append(rec.changed, fp)
}

// seenGotten：我看得到、給提示者也知道已被拿到的牌（不在我手上）有實際是 t 的。trashFinesseMe 用它判斷焦點是垃圾：
// 我自己手上被記成 t 的牌，給提示者看得到實際是不是（自我對局 4 人局 seed 33：我的 finesse position 大家都記成被 finesse
// 的 Y1、實際是 B1，給提示者用「1」點 Y1 是一般的 play clue，我卻當成 Trash Finesse 又盲打下一張）。
func (s *state) seenGotten(giver int, t ident, exclude int) bool {
	for p, h := range s.hands {
		if p == s.me {
			continue
		}
		for _, id := range h {
			if id == exclude || !s.live(id) || !s.knowsFinessed(giver, id) {
				continue
			}
			if x, ok := s.see(s.me, id); ok && x == t && (p != giver || s.giverMayKnow(s.me, id, t)) {
				return true
			}
		}
	}
	return false
}

// detectTrashFinesse（Level 14，在打出事件處理前、Level 11 detectBluff 之後呼叫）：P 盲打出沒被提示的牌 x，
//   - The Trash Finesse：x 是某個提示的接收者會把焦點直接當成的牌面（directReadings），P 在給提示者與接收者之間、
//     打的是提示當下的 finesse position，他和接收者在那之後都還沒行動——焦點是垃圾（給提示者要的是 P 這張）；
//   - The Trash Bluff：x 不是那些牌面，P 坐在 Bluff Seat、這是提示後的第一個行動（一般的 Bluff 優先，detectBluff 已判斷過）。
//
// 有別的提示要這張牌（recsWanting）、被別的提示 finesse、是 Gentleman's Discard 的牌時不算。回傳那個提示；不是則回傳 nil。
func (s *state) detectTrashFinesse(e game.Event, justClued *clueRec) *clueRec {
	if !s.knows(lvTrashFinesse) || e.Type != game.EvPlay {
		return nil
	}
	id, P, x := e.Card.ID, e.Player, identOfCard(e.Card)
	n := s.notes[id]
	if n.clued || len(s.recsWanting(id)) > 0 || s.gdCard(id) {
		return nil
	}
	for i := len(s.recs) - 1; i >= 0; i-- {
		rec := s.recs[i]
		R := rec.target
		if s.holder(rec.focus) != R || !s.between(rec.giver, R, P) || s.acted[R] > rec.seq || s.acted[P] > rec.seq ||
			rec.fpAt == nil || rec.fpAt[P] != id || n.finessed && n.finRec != rec {
			continue // 被別的提示 finesse 的牌（例如之前的提示要它當 Y1）是在接那個提示
		}
		X := s.directReadings(rec)
		if X == 0 || s.bluffBlocked(rec, P, id, x) {
			// 他可能是在接較早的提示（Level 11 同一個判斷；自我對局 5 人局 seed 237 t5：P4 盲打出 G1 是在接 t2 的 finesse，
			// 剛收到藍色的 P2 以為是 Trash Bluff，把自己的 B1 當成垃圾）
			continue
		}
		if X.has(x) || rec == justClued && s.bluffSeat(rec.giver, P) {
			return rec
		}
	}
	return nil
}

// applyTrashFinesse：rec 是 Trash Finesse / Trash Bluff。這次提示點到的新牌全是垃圾，最右邊那張右邊、沒被提示的牌全部
// Chop Move（焦點本來就在 chop 上時不 Chop Move：「At level 23 and below ... nothing extra happens」）；提示的解讀作廢，
// 別人（不是 played 這張）為它寫下的盲打筆記也作廢（trashFinesseMe：只承諾一張）。
func (s *state) applyTrashFinesse(rec *clueRec, played int) {
	R := rec.target
	for _, id := range rec.changed {
		if n, ok := s.note(id); ok && id != played && s.holder(id) >= 0 && n.finessed && n.finRec == rec {
			s.resetNote(id)
		}
	}
	last := -1
	for _, id := range rec.fresh {
		if s.holder(id) != R {
			continue
		}
		n := s.notes[id]
		n.bad, n.willPlay = true, false
		last = max(last, slices.Index(s.hands[R], id))
	}
	if !rec.chop && last >= 0 {
		var cm []int
		for _, id := range s.hands[R][last+1:] {
			if n := s.notes[id]; !n.clued && !n.cm && !n.finessed {
				cm = append(cm, id)
			}
		}
		s.chopMove(R, cm)
	}
	rec.cands, rec.fallback, rec.plan = nil, nil, nil
}
