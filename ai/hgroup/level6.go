// Level 6（docs/level-6.mdx）：Tempo Clues——Focus Shifting、Valuable Tempo Clue、Tempo Clue Chop Move（TCCM），
// 以及 TCCM 優先於 Trash Chop Move。

package hgroup

import (
	"slices"

	"hanabi/game"
)

// Level 6 的判斷會決定要不要 Chop Move，必須大家看法一致（和 Level 4 一樣）。「知道能打」「是哪張牌」照大家的筆記判斷
// （原文的 Focus Shifting 就是看筆記：被 play clue 的 r1 大家都記成 r1），但只用每個人算法都一樣的那部分（publicPoss）——
// 持有者私下的推論、只有部分人知道的 finesse、各家對「要 prompt 幾張」的推論都可能不同
// （最初直接用各家筆記與 cands 的 prompt 數時，5 人局四成的 TCCM 各家看法不一）。

// publicPoss：大家都推得出的這張牌的可能——提示資訊（扣掉已打出、打不出去的），再套上它當焦點時那個提示的解讀
// （有不需要連接牌的解讀時只看它們），
// 以及某個提示的每種解讀都要它當連接牌時的那幾種牌面（例如被 prompt 成 r2）。已知沒用的牌回傳 0。
func (s *state) publicPoss(id int) idSet {
	n := s.notes[id]
	if n.bad {
		return 0
	}
	p := n.explicit & s.useful()
	narrow := func(u idSet) {
		if q := p & u; q != 0 && u != 0 {
			p = q
		}
	}
	for i := len(s.recs) - 1; i >= 0; i-- {
		if rec := s.recs[i]; rec.focus == id && len(rec.cands) > 0 {
			// 有不需要連接牌的解讀（直接、delayed 或 save）就只看它們：「也許有人被 finesse」的解讀各家不同——
			// 看不到自己牌的人排除不了自己被 finesse，看得到的人早就排除了
			var u, direct idSet
			for _, c := range rec.cands {
				u |= setOf(c.id)
				if len(c.deps) == 0 {
					direct |= setOf(c.id)
				}
			}
			if direct != 0 {
				u = direct
			}
			narrow(u)
			break
		}
	}
	for _, rec := range s.recs {
		var u idSet
		all := len(rec.cands) > 0
		for _, c := range rec.cands {
			i := slices.IndexFunc(c.deps, func(d dep) bool { return d.card == id })
			if i < 0 {
				all = false
				break
			}
			u |= setOf(c.deps[i].id)
		}
		if all {
			narrow(u)
		}
	}
	return p
}

// publicKnown：大家都知道這張牌現在就能打（publicPoss 全是現在能打的牌面）。
func (s *state) publicKnown(id int) bool {
	p := s.publicPoss(id)
	return p != 0 && !slices.ContainsFunc(p.list(), func(i ident) bool { return !s.playableNow(i) })
}

// giverMayDoubt：給提示者看不到自己的手牌，從他的角度，接收者的牌 id 可能還是某個現在打不出去的牌面——
// 我（接收者或旁觀者）是靠他手上那張排除的：提示資訊容許、還沒用的牌面 u，剩下的都在他手上（接收者看得到、我也看得到）。
// 這時他以為接收者還不知道能打，他的 Tempo Clue 就是 Tempo Clue Chop Move
// （使用者回報 20261030-173757 t39：AI-2 用「3」點 AI-1 被白色救下的 W3，最後一張 W4 在 AI-2 手上，
// AI-1 早就推得出是 W3、沒 Chop Move K5，AI-2 卻記成 Chop Move 了，之後 AI-1 棄掉 K5）。
func (s *state) giverMayDoubt(giver, R, id int) bool {
	if giver == s.me {
		return false
	}
	n, pp := s.notes[id], s.publicPoss(id)
	for _, g := range s.hands[giver] {
		c, ok := s.card(g)
		if !ok {
			continue
		}
		u := identOfCard(c)
		if n.explicit.has(u) && s.useful().has(u) && !pp.has(u) && !s.playableNow(u) && s.remainingFor(R, u) == 0 {
			return true
		}
	}
	return false
}

// publicElsewhere：除了 except，有已提示的牌大家都知道確定是 m。
func (s *state) publicElsewhere(m ident, except int) bool {
	for _, h := range s.hands {
		for _, id := range h {
			if id != except && s.notes[id].clued {
				if t, ok := s.publicPoss(id).single(); ok && t == m {
					return true
				}
			}
		}
	}
	return false
}

// publicElsewhereIf：照「焦點 focus 是 t」這個讀法，別人（看得到焦點的人）手上有已提示的牌大家都知道確定是 m——它的 publicPoss
// 只多出 t：持有者看得到焦點就是 t，依 Good Touch 排除。使用者回報 20261201-163826 t20：AI-1 的白牌是「W4 或 W5」，
// AI-3 用白色點 AI-2 被「5」救下的 W5，AI-2 從提示就知道自己的是 W5、AI-1 看得到它所以早知道自己的是 W4——
// 這個 Tempo Clue 只讓 W5 多打出，是 TCCM（以前因為 W4 不是大家都知道的而算成有價值）。
func (s *state) publicElsewhereIf(m ident, focus int, t ident) bool {
	R := s.holder(focus)
	for pl, h := range s.hands {
		if pl == R {
			continue
		}
		for _, id := range h {
			if id != focus && s.notes[id].clued {
				if u, ok := (s.publicPoss(id) &^ setOf(t)).single(); ok && u == m {
					return true
				}
			}
		}
	}
	return false
}

// tempoFocus：只點到已被提示的牌（Tempo Clue）時的焦點是最左邊那張。Level 6 Focus Shifting：它已經知道能打、
// 而點到的牌中還有不知道能打的，焦點移到最左邊那張不知道能打的牌（全都知道能打就是 Burn Clue，仍是最左邊）。
// cards 是點到的舊牌。例如紅色點到 r1（被 play clue 的焦點）與另一張紅牌，再次紅色時焦點是後者。
func (s *state) tempoFocus(R int, cards []int) int {
	first := -1
	for _, id := range s.hands[R] {
		if !slices.Contains(cards, id) {
			continue
		}
		if first < 0 {
			first = id
		}
		if !s.knows(lvTempo) || !s.publicKnown(id) {
			return id
		}
	}
	return first
}

// tempoOverTrash（Level 6）：「同時像 Tempo Clue 又像 Trash Chop Move」的提示當成 Tempo Clue（比較自然的一手）：
// 點到的新牌依提示本身全是大家都知道的垃圾，而點到的已提示牌中有還不知道能打的。成立時焦點改成那張舊牌，
// 新牌是已知垃圾（it.trashNew）。挑戰題 Tempo or Trash?：紅色點到新的垃圾 r1 與被 5 Save 的 r5，
// 是 r5 的 TCCM（只 Chop Move chop），不是 Trash Chop Move（Chop Move 新牌右邊全部）。
func (s *state) tempoOverTrash(R int, touched, fresh []int, it *interp) bool {
	if !s.knows(lvTempo) || len(fresh) == 0 {
		return false
	}
	var old []int
	for _, y := range touched {
		n := s.notes[y]
		switch {
		case !n.clued:
			// 依提示本身是垃圾：包括這個提示補完資訊的另一張舊牌就是那張（例如紅色把「5」補成 r5，新的紅牌就不是 r5）
			for _, i := range it.explicit[y].list() {
				if !s.trash(i) && !s.knownElsewhere(i, y) && !slices.ContainsFunc(touched, func(z int) bool {
					t, ok := it.explicit[z].single()
					return z != y && ok && t == i
				}) {
					return false
				}
			}
		case s.trashFor(y, n.explicit):
			// 提示本身早就確定沒用的舊牌（例如其他 1 都打出後的「1」）不是 Tempo Clue 的對象，和新的垃圾一樣
			// （使用者回報 20261030-095942 t58：白色點到已知垃圾的 W1 與新的 W3，以前被當成 W1 的 Tempo Clue、沒人看得懂，
			// 終局拖延找不到提示而棄牌）
		case !n.bad:
			old = append(old, y)
		}
	}
	if !slices.ContainsFunc(old, func(y int) bool { return !s.publicKnown(y) }) {
		return false
	}
	it.tempo, it.trashNew, it.focus, it.chopFocus = true, slices.DeleteFunc(slices.Clone(touched), func(y int) bool { return slices.Contains(old, y) }), s.tempoFocus(R, old), false
	return true
}

// tempoTarget：Tempo Clue 的焦點大家都知道輪到時能打、而且只靠這一張：接收者角度的每種 play 解讀，中間缺的牌都已在別處、
// 大家都知道是那張（publicPoss 確定；挑戰題 Tempo or Trash? 的 r5：r3、r4 都已被提示）。中間缺的牌要 prompt 別人的
// 已提示牌（它還不確定是那張）或 finesse 時，這個提示會讓兩張以上的牌打出，是有價值的 Tempo Clue（原文第 1 種），不 Chop Move。
// 回傳焦點可能的牌面。
func (s *state) tempoTarget(it *interp) (idSet, bool) {
	// 焦點本來就是 play clue 的焦點、大家都知道是 t、等著打（中間缺的牌之前的提示已經安排好）：這個提示沒有讓任何牌多打出
	// （使用者回報 20261110-101232 t15：「4」點 AI-3 的 G4、finesse AI-1 的 G2、prompt 他綠色的 G3，AI-1 盲打 G2 後大家都知道，
	// AI-2 再用綠色點 G4、G3，以前因為 G3 那張的共同筆記還是「G3 或 G5」而不算 TCCM）
	if u, ok := s.publicPoss(it.focus).single(); ok && s.notes[it.focus].willPlay && slices.ContainsFunc(it.cands, func(c cand) bool { return c.id == u }) {
		return setOf(u), true
	}
	var ts idSet
	truth, seen := s.see(s.me, it.focus)
	for _, c := range it.cands {
		// 要我自己盲打的解讀：我看不到自己的牌才會有它，別人都看得到我的牌；我看得到焦點、它不是那張時就不成立
		if seen && c.id != truth && slices.ContainsFunc(c.deps, func(d dep) bool { return d.player == s.me && d.finesse }) {
			continue
		}
		if c.save {
			return 0, false
		}
		t := c.id
		for r := s.stacks[t.color()] + 1; r < t.rank(); r++ {
			if !s.publicElsewhere(identOf(t.color(), r), it.focus) && !s.publicElsewhereIf(identOf(t.color(), r), it.focus, t) {
				return 0, false
			}
		}
		ts |= setOf(t)
	}
	return ts, ts != 0
}

// tempoValuable（Level 6 The Valuable Tempo Clue）：大家都知道這個 Tempo Clue 有價值（焦點的可能牌面是 ts）——
//  1. 讓兩張以上已被提示的牌能打：另一張被點到的已提示牌因此確定現在就能打（挑戰題 Filling in, I 的 b3、g3）；
//     中間缺的牌要靠這個提示 prompt / finesse 出來的情況，tempoTarget 已排除；
//  2. 焦點不是 5，而且現在 prompt 它的話會 prompt 到接收者另一張已提示的牌（依 prompt 的順序，提示資訊容許它是那張；
//     不看筆記上的推論——那張已知能打、或推得出是別張也算）。
//
// 第 3 種「打出它會讓鎖手的人解鎖」：接收者鎖手時沒有 chop 可以 Chop Move，tempoChopMove 本來就不成立。
// 提示當下就判斷（原文：只看提示後的那一回合，免得各家不同步）。
func (s *state) tempoValuable(giver, R int, it *interp, touched []int, ts idSet) bool {
	if s.tempoExtraPlays(it, touched) > 0 {
		return true
	}
	if s.resolvesViaOwn(R, it.focus) {
		return false
	}
	for _, t := range ts.list() {
		if t.rank() == game.MaxRank {
			return false
		}
		// 焦點本來就是 play clue 的焦點、大家都知道是 t（例如 delayed play clue 等著前面的牌打出）：他本來就會打，
		// 這個提示沒有讓任何牌多打出（使用者回報 20261027-145109 t35：黃色已經讓使用者 slot 5 的 Y4 等著打，
		// AI-1 又用「4」點它，以前因為 slot 2 的黃牌會先被 prompt 而算成有價值）
		if u, ok := s.publicPoss(it.focus).single(); ok && u == t && s.notes[it.focus].willPlay {
			return false
		}
		// 焦點在這次提示之前，光靠提示資訊就確定是 t：持有者早就知道，中間缺的牌（tempoTarget 確認過都在別處）打出後他自然會打，
		// 別張也輪不到它的 prompt（要 prompt t 不會落在不確定的牌上）——這個提示沒有讓任何牌多打出。使用者回報 20261126-151330 t38：
		// AI-3 的 slot 4 早已被提示成確定的 W3，AI-1 用「3」再點它（一起點到垃圾 B3），因為左邊白色的 W2 提示資訊也容許 W3
		// 就算成有價值的 play clue，白花一個提示
		if u, ok := s.notes[it.focus].explicit.single(); ok && u == t {
			return false
		}
		blocked := false
		for _, id := range s.promptOrder(R) {
			n := s.notes[id]
			// prompt 會落在哪張只看提示本身的資訊（正面提示，加上負面提示能排除的），不看筆記上的其他推論（使用者的規則）：
			// 只要提示資訊容許它是 t，要 prompt t 時就會先落在它身上，焦點輪不到（使用者指正 20261020-120718 t24：slot 4、5 都只被
			// 「3」點過，slot 4 雖然已知能打、之後也推得出是 r3，白色點 slot 5 仍是有價值的）。
			// 例外是本來就會被打出去的 play clue 焦點（playsAnyway，例如被記成 r1 的牌不擋 r2）
			if n.clued && !n.bad && n.explicit.has(t) {
				if id != it.focus && s.playsAnyway(giver, id, t) {
					continue
				}
				blocked = id != it.focus
				break
			}
		}
		if !blocked {
			return false
		}
	}
	return true
}

// resolvesViaOwn：焦點早就是 R 收到的某個 play clue 的焦點，那個提示的直接解讀（不需要連接牌的，同 publicPoss）每一種
// 都是現在就能打、或中間缺的牌都可能是 R 自己手上大家都知道現在能打的已提示牌，或已在別處、大家都知道是那張
// （publicElsewhere，delayed play clue 等的牌）——那些牌打出後焦點一定變成能打，
// 這個 Tempo Clue 只是換了打的順序，沒有讓任何牌多打出，不是有價值的 Tempo Clue（是 TCCM）。
// 使用者回報 20261120-093408 t16：「3」點到使用者 chop 上的 R3（直接解讀 R3 / Y3 / B3，B2 在 AI-1 手上、大家都知道），
// AI-3 再用紅色點它，以前因為紅色的 prompt 會先落在 slot 1 另一張「3」而算成有價值，沒 Chop Move chop 上的 G5。
// 和 20261020-120718 的差別：那裡的 slot 5 只被「3」點過、不是 play clue 的焦點，不補白色就不會打。
// 使用者回報 20261116-172707 t6：黃色點到 AI-3 新抽的 Y1 和「1」點過的 M1，焦點可能是 Y1 / M1，或接在 M1 / Y1 後面的
// Y2 / M2；AI-1 再用「1」點它被當成有價值的 play clue，沒去救 AI-2 chop 上的 M5。
func (s *state) resolvesViaOwn(R, focus int) bool {
	for i := len(s.recs) - 1; i >= 0; i-- {
		rec := s.recs[i]
		if rec.focus != focus || rec.target != R {
			continue
		}
		direct := 0
		for _, c := range rec.cands {
			if c.save {
				return false
			}
			if len(c.deps) > 0 {
				continue
			}
			for r := s.stacks[c.id.color()] + 1; r < c.id.rank(); r++ {
				m := identOf(c.id.color(), r)
				if !slices.ContainsFunc(s.hands[R], func(y int) bool {
					return y != focus && s.notes[y].clued && s.publicKnown(y) && s.publicPoss(y).has(m)
				}) && !s.publicElsewhere(m, focus) {
					return false
				}
			}
			direct++
		}
		return direct > 0
	}
	return false
}

// playsAnyway：id 是某個 play clue 的焦點，它的直接解讀（不需要連接牌的）全都是現在就能打、又不是 t 的牌——
// 它本來就會被打出去，不會擋住 t 的 prompt（使用者的例子：紅色點到 slot 1、2，slot 1 被記成 r1；再一次紅色時
// r2 的 prompt 會落在 slot 2，是 Tempo Clue Chop Move）。只看直接解讀：「也許有人被 finesse」的解讀各家不同（同 publicPoss）。
// 需要連接牌的解讀就算是 t 也不算（使用者回報 20261110-094805 t15：紅色點使用者的 R2、R3，slot 1 還留著「R3，finesse 某人的 R2」，
// AI-2 再用「3」點 slot 2，以前因此算成有價值、不 Chop Move）；直接解讀可能是 t、又有要 finesse 的解讀時照樣擋住——它不一定
// 會被打出，真的有人 prompt t 會落在它身上（例如綠色焦點可能是 G1 或要 finesse 的彩虹 M3，「1」再點另一張綠牌是有價值的）。
// 只靠 prompt 的解讀（delayed play clue；接在別處已被拿到、大家都知道是那張的牌後面、不需要連接牌的也是）也算本來就會打：使用者回報 20261124-114454 t10：你 slot 1 的「3」大家都記成 W3、
// 等 prompt AI-3 的 W2，AI-1 用藍色點 slot 2 的 B3，以前因為 slot 1 的提示資訊容許 B3 而算成有價值，沒 Chop Move。
// 我是給提示者時，之前的提示裡要我盲打、但我知道不是的解讀不算（failsOnMyTurn）：我這手給提示、不盲打，大家就排除了它
// （同 interpret 給提示者分支的 overlay）。使用者回報 20261215-093442 t11：使用者「2」點 AI-3 的 Y2（焦點）、B2，AI-2 以為
// slot 1 還可能是「G2，finesse 我的 G1」，藍色點 slot 3 就被算成有價值的 play clue；其他人都看得到 AI-2 沒有 G1、
// AI-2 給提示後這個讀法也不成立，slot 1 一定會被打出，藍色是 TCCM（AI-3 也照 TCCM 讀了）。
func (s *state) playsAnyway(giver, id int, t ident) bool {
	for i := len(s.recs) - 1; i >= 0; i-- {
		rec := s.recs[i]
		if rec.focus != id {
			continue
		}
		direct := 0
		finesse, isT := false, false
		for _, c := range rec.cands {
			if giver == s.me && s.failsOnMyTurn(rec, c) {
				continue
			}
			if c.save {
				return false
			}
			if slices.ContainsFunc(c.deps, func(d dep) bool { return d.finesse }) {
				finesse = true
				continue
			}
			// 只靠 prompt 的 delayed play clue（被 prompt 的是大家都知道的已提示牌）也一樣：那些牌打出後它就會被打出
			if c.id == t {
				isT = true
			}
			// 不需要連接牌、還不能打的直接解讀：接在別人已被拿到的牌後面的 delayed play clue，中間缺的牌都已在別處、
			// 大家都知道是那張時也一樣本來就會打（使用者回報 20261203-114250 t10：你藍色點 AI-3 的 B3、B4，B3 等 AI-2 被藍色
			// 點到的 B2；AI-1 用「4」點 B4，以前因為 B3 那張的提示資訊容許 B4、又還不能打而算成有價值，AI-3 沒 Chop Move）
			// 中間缺的牌可能是某張大家都知道現在能打的已提示牌也一樣：它一定會被打出，是那張這個解讀就能打，不是的話
			// 這個解讀就不成立、只剩其他解讀（使用者回報 20261211-100810 t6：slot 1 的 G2 讀法等 AI-2 被「1」點到、
			// 大家都知道能打的「Y1、G1 或 W1」）
			if len(c.deps) == 0 && !s.playableNow(c.id) {
				for r := s.stacks[c.id.color()] + 1; r < c.id.rank(); r++ {
					if m := identOf(c.id.color(), r); !s.publicElsewhere(m, id) && !s.knownPlayableMaybe(m, id) {
						return false
					}
				}
			}
			direct++
		}
		// 某個解讀就是 t 時，只有它一定會被打出（沒有要 finesse 的解讀）才不擋：照哪種讀法它都會被打出去，之後 t 的 prompt
		// 就輪得到別張（使用者回報 20261211-100810 t6：AI-3 slot 1 的「2」是「R2 或 G2」（G2 等 AI-2 被「1」點到的牌），
		// AI-1 用紅色點 slot 2 的 R2，slot 1 不管是哪張，AI-2 打出那張 1 後一定會打出，紅色只讓 R2 早一點確定，是 TCCM）
		if isT && finesse {
			return false
		}
		return direct > 0
	}
	return false
}

// knownPlayableMaybe：除了 except，有已提示、大家都知道現在就能打（publicKnown）、可能是 m 的牌。
func (s *state) knownPlayableMaybe(m ident, except int) bool {
	for _, h := range s.hands {
		for _, y := range h {
			if y != except && s.notes[y].clued && s.publicKnown(y) && s.publicPoss(y).has(m) {
				return true
			}
		}
	}
	return false
}

// tempoExtraPlays：Tempo Clue 點到的其他已提示牌中，提示前大家不知道能打、提示後確定現在就能打的張數。
func (s *state) tempoExtraPlays(it *interp, touched []int) int {
	n := 0
	for _, y := range touched {
		if y == it.focus || !s.notes[y].clued || s.publicKnown(y) {
			continue
		}
		if p := s.publicPoss(y) & it.explicit[y]; p != 0 && !slices.ContainsFunc(p.list(), func(i ident) bool { return !s.playableNow(i) }) {
			n++
		}
	}
	return n
}

// stallSituation（Level 6 The Tempo Clue Stall；細節見 Level 9 的 Stall Table）：大家都看得出 giver 這一手是在拖延：
// 提示滿 8、他鎖手（不能棄牌），或終局（pace ≤ 1 或牌堆只剩 1 張，Level 8 的被迫拖延）。
// 這時沒有價值的 Tempo Clue 只是拖延；其他時候（包括 Early Game）就是 Tempo Clue Chop Move。
func (s *state) stallSituation(giver int) bool {
	return s.mustStall(giver) || s.deck > 0 && (s.deck <= 1 || s.publicPace() <= 1)
}

// publicPace 是大家都算得出的 pace（Level 8）：分數 + 牌堆張數 + 人數 − 還拿得到的最高分。
func (s *state) publicPace() int {
	best, score := 0, 0
	for _, c := range s.colors {
		score += int(s.stacks[c])
		for r := game.Rank(1); r <= game.MaxRank; r++ {
			if r > s.stacks[c] && s.discarded[identOf(c, r)] >= identOf(c, r).copies() {
				break
			}
			best++
		}
	}
	return score + s.deck + s.n - best
}

// tempoChopMove（Level 6 The Tempo Clue Chop Move）：沒有價值的 Tempo Clue 不在拖延的情況下給，一定另有用意——
// 除了讓焦點打出，還 Chop Move 接收者 chop 上的牌。點到的牌都要是之前就被提示過的（被 finesse 的不算，
// 不是每個人都知道）、焦點本來大家不知道能打（否則是 Burn Clue）、輪到時能打而且只靠這一張（tempoTarget）。
// 有價值的 Tempo Clue 記在 it.valuable（和一般 play clue 一樣，可以隨時給）。
func (s *state) tempoChopMove(giver, R int, it *interp, touched []int) {
	// Level 8 終局不 Chop Move：沒有價值的 Tempo Clue 只是讓焦點打出（拖延）
	if !s.knows(lvTempo) || !it.tempo || s.publicKnown(it.focus) && !s.giverMayDoubt(giver, R, it.focus) || s.endGame() ||
		slices.ContainsFunc(touched, func(y int) bool { return !s.notes[y].clued && !slices.Contains(it.trashNew, y) }) {
		return
	}
	ts, ok := s.tempoTarget(it)
	if !ok {
		return
	}
	if s.tempoValuable(giver, R, it, touched, ts) {
		it.valuable = true
		return
	}
	chop := s.publicChop(R, touched)
	if chop < 0 || s.stallSituation(giver) {
		return
	}
	it.cmKind, it.cm = cmTempo, []int{chop}
}

// publicChop：R 最右邊沒被提示、沒被 Chop Move、這次也沒被點到的牌（被 finesse 的牌不是每個人都知道，不跳過）。
func (s *state) publicChop(R int, touched []int) int {
	h := s.hands[R]
	for i := len(h) - 1; i >= 0; i-- {
		if n := s.notes[h[i]]; !n.clued && !n.cm && !slices.Contains(touched, h[i]) {
			return h[i]
		}
	}
	return -1
}

// oneAwayValuable（Level 6 The Value of One-Away-From-Playable Cards）：p 的牌 id 是差一張就能打的牌，
// 而且是唯一看得到的那張（不在別人手上、沒有已被拿到的同一張，也不可能是我不確定的已提示牌）。
// 照慣例不能直接用 play / save clue 救它，但值得用 Chop Move 間接保護，或用 Discard Modulation 讓它晚點被棄。
func (s *state) oneAwayValuable(p, id int) bool {
	t := identOfCard(s.cards[id])
	if s.trash(t) || t.rank() != s.stacks[t.color()]+2 || s.gottenAs(s.me, s.me, t, id) || s.maybeMine(t) {
		return false
	}
	for q, h := range s.hands {
		for _, o := range h {
			if q != s.me && o != id && identOfCard(s.cards[o]) == t {
				return false
			}
		}
	}
	return true
}

// discardModulation（Level 6 Discard Modulation）：我要給的 play clue，下一位也能給出同樣的結果（接收者不是他、
// 計畫也不用到他或我的牌），而他的 chop 是高價值、又不能直接救的牌（差一張就能打，oneAwayValuable），
// 他也沒有別的事可做（會棄 chop）：我棄牌、讓他給這個提示，他的 chop 就多保住一陣子。
// Early Game 必須先給完 play / save clue，不這樣做。
func (s *state) discardModulation(ev clueEval, hints int) bool {
	if !s.knows(lvTempo) || !s.midGame || hints >= game.MaxHints || ev.kind != kindPlay || s.myDDA() {
		return false
	}
	N := (s.me + 1) % s.n
	if ev.target == N || slices.ContainsFunc(ev.plan, func(d dep) bool { return d.player == N || d.player == s.me }) {
		return false
	}
	c := s.chop(N)
	return c >= 0 && !s.keepsChop(N) && !s.needsSave(N, c) && s.oneAwayValuable(N, c) && s.chop(s.me) >= 0
}
