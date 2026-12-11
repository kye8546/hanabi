// Level 9（docs/level-9.mdx）Stalling：Stall Table 的拖延情況與嚴重度、Double Discard Avoidance。

package hgroup

import (
	"slices"

	"hanabi/game"
)

// ddaRec：Level 9 Double Discard Avoidance。上一位剛棄掉（或打錯）牌面 id，它只剩最後一張，
// 而 target（下一位）的 chop 依提示本身可能就是它——他這一手棄 chop 可能就棄掉最後一張。
type ddaRec struct {
	target int
	id     ident
	// holder：最後那張在第三人（不是 target）手上、我看得到時是他，否則 -1。這時 target 看得到它，不是 Double Discard
	// Situation——只有 holder 看不到自己的牌，仍以為是（sim.ddaHolderView 模擬他的讀法）
	holder int
}

// detectDDA：p 剛棄掉（或打錯）牌面 id 之後，下一位是否處在 Double Discard Situation（原文的定義：上一位棄牌或打錯，
// 而這一位棄牌可能棄掉那張牌的最後一張）。「可能」照大家都知道的資訊：他 chop 上的牌依提示本身可能是它
// （hanabi-bot 同樣用共同的可能牌面）。只剩一張的牌本來就有的（例如 5）不算：這次棄牌沒有讓它變成最後一張。
// Sarcastic Discard 也不算：棄牌的人表示最後那張在別人已被拿到的牌裡，不會在 chop 上
// （使用者回報 20261030-151814 t27：使用者 Sarcastic Discard 掉 R2，AI-1 以為自己 chop 可能是最後的 R2 而拖延）。
func (s *state) detectDDA(p int, id ident, sarcastic bool) *ddaRec {
	if !s.knows(lvStall) || sarcastic || id.copies() < 2 || !s.critical(id) {
		return nil
	}
	q := (p + 1) % s.n
	if c := s.publicChop(q, nil); c < 0 || !s.notes[c].explicit.has(id) {
		return nil
	}
	// 原文：「Since Bob does not see the red 4 in anyone else's hand ... Bob knows that he is currently in a Double
	// Discard Situation」——最後那張在別人（不是他）手上、他看得到時就不是。我看得到它在第三人手上，他也看得到
	// （記下 holder；它在我手上時我看不到，照舊當成可能）。使用者回報 20261119-172721 t25：AI-3 棄掉一張 B4，另一張在 AI-3 手上，
	// 使用者的 chop 依提示可能是 B4，大家就把他重新點 AI-1 已知 G5 的「5」當成拖延，沒人接 finesse
	for r, h := range s.hands {
		if r == q || r == s.me {
			continue
		}
		for _, cid := range h {
			if c, ok := s.card(cid); ok && identOfCard(c) == id {
				return &ddaRec{target: q, id: id, holder: r}
			}
		}
	}
	return &ddaRec{target: q, id: id, holder: -1}
}

// ddaMine：最後那張在我手上，我現在推得出確定是哪張——我知道 target 看得到它，他不是 Double Discard Situation
// （detectDDA 不看我的牌：棄牌當下我也許還分不出來，之後的提示資訊才讓我確定，所以每次判斷時重看；
// 解讀提示時連這次提示的負向資訊一起算，sim.clueEx）。
// 使用者回報 20261202-162110 t25：AI-3 棄掉 W3，最後一張是 AI-1 被「3」點到的牌，使用者用綠色點 AI-1 的 G2
// （要 Reverse Finesse AI-3 的 G1），沒點到的那張「3」因此確定是 W3；AI-1 以前仍把使用者當成 Double Discard
// Situation、讀成 Fill-In Clue，t26 直接提示 AI-3 的 G1。
func (s *state) ddaMine() bool {
	if s.dda.target == s.me {
		return false
	}
	for _, c := range s.hands[s.me] {
		p := s.myPoss(c)
		if ex, ok := s.clueEx[c]; ok && p&ex != 0 {
			p &= ex
		}
		if x, ok := p.single(); ok && x == s.dda.id {
			return true
		}
	}
	return false
}

// myDDA：我這一手處在 Double Discard Situation——依我自己的推論，chop 上的牌可能就是那張最後一張
// （我看得到它在別人手上就不是）。這時不棄 chop，改給提示（拖延提示也可以）。
func (s *state) myDDA() bool {
	if s.dda == nil || s.dda.target != s.me {
		return false
	}
	c := s.chop(s.me)
	return c >= 0 && s.myPoss(c).has(s.dda.id)
}

// stallSeverity（Level 9 Stall Table）：giver 這一手的拖延情況嚴重度。4 = 提示滿 8（第一回合除外）、3 = 鎖手、
// 2 = Double Discard Situation 或被 Scream / Shout Discard 叫到、1 = Early Game、0 = 一般情況。
// Double Discard Situation 中，他手上有大家都知道能打 / 沒用的牌時（loaded）不必拖延，不算。
// 只用大家都知道的條件：試過再加上「看得到他還有更好的提示」，各家看到的牌不同（見 stallValid），
// 5 Stall / 5's Chop Move 等讀法不一致，Black 4 人局 1000 局 -0.06。
// 嚴重度越高，能當成拖延的提示越多（5 Stall 從 1 起，Tempo Clue Stall、Fill-In Clue、Hard Burn 從 2 起）。
func (s *state) stallSeverity(giver int) int {
	switch {
	case s.hints >= game.MaxHints && s.moved:
		return 4
	case s.chop(giver) < 0:
		return 3
	case s.screamed(giver) || s.dda != nil && s.dda.target == giver && (s.dda.holder < 0 && !s.ddaMine() || s.ddaHolderView) && !s.loaded(giver):
		return 2
	case !s.midGame:
		return 1
	}
	return 0
}

// stallValid（Level 9 Stall Table 的優先順序）：giver 在拖延情況下給的提示，大家才把它當成拖延提示。
// 他手上有大家都知道能打的牌、或（還能棄牌時）大家都知道沒用的牌，就不必拖延（5 Stalls are a Last Resort，
// hanabi-bot 的 giver_loaded）。被 Scream / Shout 叫到的人（Level 7）一定要給提示，不看這個。
// 原文另外說「看得到他還有更好的提示可給，大家就知道他不是在拖延」，但每個人看得到的牌不同（看不到自己的手牌，
// 被 finesse 的人常常就是那個「更好的提示」的對象），試過照做：各家讀法不一致，3000 局 3–5 人局略差（Rainbow -0.02–0.05），
// 不採用——拖延情況下大家一律照拖延解讀。
func (s *state) stallValid(giver int) bool {
	return s.screamed(giver) || !s.loaded(giver)
}

// loaded：p 手上有大家都知道能打的牌，或（還能棄牌時）大家都知道沒用的牌——他有事可做，不必拖延。
func (s *state) loaded(p int) bool {
	return s.publicPlayable(p, -1) || s.hints < game.MaxHints && s.hasPublicTrash(p, -1)
}

// fiveStallTarget（Level 9 Early Game）：p 手上可以被 5 Stall 的牌（沒被提示、沒被 Chop Move、不在 chop 上的 5，
// 不含 used）中最靠近 chop 的那張；沒有則回傳 -1。
func (s *state) fiveStallTarget(p int, used []int) int {
	best, bestDist := -1, 0
	for _, id := range s.hands[p] {
		if c := s.cards[id]; c.Rank != game.MaxRank || s.gotten(id) || s.notes[id].cm || id == s.chop(p) || slices.Contains(used, id) {
			continue
		}
		if d := s.chopDistance(p, id); best < 0 || d < bestDist {
			best, bestDist = id, d
		}
	}
	return best
}

// chopDistance：p 的牌 id 右邊還有幾張沒被提示、沒被 Chop Move 的牌（chop 左邊一張是 1；原文 5 Stalls Closest to Chop 的「one-away from chop」）。
func (s *state) chopDistance(p, id int) int {
	h := s.hands[p]
	d := 0
	for _, o := range h[slices.Index(h, id)+1:] {
		if !s.gotten(o) && !s.notes[o].cm {
			d++
		}
	}
	return d
}

// stallDistance（Level 9 5 Stalls Closest to Chop）：5 Stall e 點到的新 5 中最靠近 chop 的那張離 chop 多遠。
func (s *state) stallDistance(e clueEval) int {
	d := -1
	for _, id := range e.touched {
		if !s.gotten(id) && !s.notes[id].cm {
			if x := s.chopDistance(e.target, id); d < 0 || x < d {
				d = x
			}
		}
	}
	return d
}

// anySaveStall（Level 9 Stall Table 的 Locked Hand Save / 8 Clue Save）：giver 在拖延情況下給的這個提示只是救下焦點
// （任何有用的牌，不只 critical / 2 / 5），不是 play clue——只有直接能打的牌面可能讓人打出，不會有人照它盲打。
//   - Locked Hand Save：giver 鎖手（嚴重度 3），點到接收者 chop 上的新牌，而且提示後接收者沒有鎖手。
//   - 8 Clue Save：提示滿 8（嚴重度 4，第一回合除外），點到新牌、沒點到 slot 1。
//
// 給提示者有事可做時不是拖延（stallValid）。hanabi-bot 在鎖手時的嚴重度 3 以上
// 都允許 Locked Hand Save（提示滿 8 時 chop 本來就在 8 Clue Save 的範圍內）。
func (s *state) anySaveStall(giver, R int, touched []int, it *interp) bool {
	if !s.knows(lvStall) || it.fix || it.cmKind != 0 || it.endStall || len(it.newCards) == 0 {
		return false
	}
	switch sev := s.stallSeverity(giver); {
	case sev == 4 && !slices.Contains(touched, s.hands[R][0]):
	case sev >= 3 && it.chopFocus && s.publicChop(R, touched) >= 0:
	default:
		return false
	}
	return s.stallValid(giver)
}

// normalSaveFirst（Level 9 Stall Table 的優先順序）：拖延時的 Locked Hand Save / 8 Clue Save 是優先度 4，chop 上的 t 能用
// 優先度 1 的一般 save clue 救（2 Save、5 Save 都要用數字；Black 的黑 2 也是）時，給提示者不會改用顏色做優先度 4 的救牌——
// 用顏色點到 chop 上的 t 就不是拖延的救牌，照一般的 play clue 讀（連 finesse 都算）。critical 的非黑 2 用顏色救本來就是
// 一般的 save clue，不受影響。使用者回報 20261210-173224 t17：使用者鎖手，綠色點 AI-2 chop 上的 G2、要 Reverse Finesse
// AI-3 的 G1，AI-3 以前讀成 Locked Hand Save 而不盲打；使用者的理由：要救 2 就會給「2」。
func (s *state) normalSaveFirst(it *interp, h game.Hint, t ident) bool {
	if !it.chopFocus || h.Kind != game.HintColor {
		return false
	}
	switch t.rank() {
	case game.MaxRank:
		return true
	case 2:
		return !s.critical(t) || t.color() == game.Black
	}
	return false
}

// anxietySlot（Level 9 The Anxiety Play）：鎖手的 p 在提示 0 個時要打的牌——最可能能打的那張（筆記扣掉沒用的牌面後，
// 能打的牌面所佔的比例），一樣時打最左邊的（Leftmost Playable Principle）。都不可能能打時回傳 -1（他只能棄牌）。
// 原文：刻意讓鎖手的人停在 0 個提示，就表示他有一張牌能打。
func (s *state) anxietySlot(p int) int {
	best, bestP := -1, 0.0
	for slot, id := range s.hands[p] {
		n := s.notes[id]
		if n.bad {
			continue
		}
		poss := n.poss
		if p == s.me {
			poss = s.myPoss(id)
		}
		if u := poss & s.useful(); u != 0 {
			poss = u
		}
		k := 0
		for _, i := range poss.list() {
			if s.playableNow(i) {
				k++
			}
		}
		if pr := float64(k) / float64(max(poss.count(), 1)); pr > bestP {
			best, bestP = slot, pr
		}
	}
	return best
}

// leavesLockedAnxious（Level 9 The Anxiety Play）：我做了 a 之後提示是 0 個、下一位鎖手又不知道有牌可打——他就會
// 打出最可能能打的牌（anxietySlot）；我看得到那張其實不能打（或他沒有可打的候選）時回傳 true。a 是提示他、讓他從此鎖手的
// 提示時，他要打哪張不好預測，一律算會打錯。原文：「If the team is out of clues and someone's hand is fully clued, then you
// have to discard to generate a clue for them. Similarly, if there is only 1 clue left, you cannot steal it from them.」
// feedDeferrable：提示 0 個時棄牌、他的下一位鎖手（只看被提示、被 Chop Move 的牌，大家看法一致）——Level 9 規定必須棄牌
// 換一個提示給他（原文：「you have to discard to generate a clue for them」），這是比盲打更急的事：手上有該盲打的 finesse 的人
// 這樣棄牌，不算沒接 finesse，下一手再盲打（和 Level 5 Urgency Principle 的例外同一個道理）。
// 使用者回報 20261112-093345：t30 綠色點 AI-2 的 G5、finesse AI-3 的 G4，t32 提示 0 個、使用者鎖手，AI-3 棄牌換提示給他，
// 大家都當成 AI-3 沒接 finesse，AI-3 自己也忘了那張是 G4，之後一直沒盲打。
func (s *state) feedDeferrable(e game.Event) bool {
	if !s.knows(lvStall) || e.Type != game.EvDiscard || s.hints > 0 {
		return false
	}
	next := (e.Player + 1) % s.n
	return next != e.Player && s.publicChop(next, nil) < 0
}

func (s *state) leavesLockedAnxious(a game.Action, hints int) bool {
	if !s.knows(lvStall) || a.Type == game.ActDiscard {
		return false
	}
	if a.Type == game.ActHint {
		hints--
	} else if c, ok := s.myPoss(s.hands[s.me][a.Slot]).single(); ok && s.playableNow(c) {
		if c.rank() == game.MaxRank {
			hints++ // 打出 5 換回一個提示
		}
		// 照我打出之後的煙火判斷他要打的牌（例如我打出的正是他那張的同一張，他那張就不能打了）
		old := s.stacks[c.color()]
		s.stacks[c.color()] = c.rank()
		defer func() { s.stacks[c.color()] = old }()
	}
	next := (s.me + 1) % s.n
	if hints > 0 || next == s.me {
		return false
	}
	if a.Type == game.ActHint && a.Target == next {
		h := a.Hint
		var touched []int
		for _, id := range s.hands[next] {
			if h.Matches(s.cards[id]) {
				touched = append(touched, id)
			}
		}
		if pc := s.publicChop(next, nil); pc >= 0 {
			it := s.interpret(s.me, next, h, touched) // Chop Move 的牌也算保護住了
			saved := append(touched, it.cm...)
			if s.n > 2 && s.knowsPlayNow(it) {
				// 這個提示讓他確定有牌可打：他下一手打牌、抽到新牌就不再鎖手，不會 Anxiety Play
				// （使用者回報 20261110-154627 t30：紅色讓 AI-2 確定 R4 能打、slot 1 是垃圾，以前被當成讓他鎖手而改給別的）。
				// 2 人局不套用：他打完輪到我，提示仍是 0，常換成我鎖手（3000 局 Black / Rainbow Lv11 2 人局 -0.05 / -0.03、
				// Black 三閃電 10 → 19 局；3–5 人局 +0.01–0.02）
				return false
			}
			if s.n == 2 && slices.Contains(saved, pc) && s.critical(identOfCard(s.cards[pc])) && !s.keepsChop(next) {
				// 2 人局，這個提示救下他 chop 上的 critical：改棄牌換提示的話，他沒牌可打、只能提示我，多半沒事可做，
				// 下一手就棄掉它（確定少分），寧可讓他鎖手、之後 Anxiety Play 可能打錯（閃電，打掉的牌也許還有另一張）。
				// 3 人以上他常有提示可給（給別人或給我），會去給提示、不棄 chop，照舊棄牌換提示（套用時 3–5 人局
				// 10000 局 -0.05–0.12，加上「他沒有提示可給別人」的條件仍 -0.03–0.05）
				// （使用者回報 20261030-120740 t30：AI-1 棄牌換提示，使用者接著棄掉 chop 上的 Y5）
				return false
			}
			return s.chopAfter(next, saved) < 0
		}
		// 他本來就鎖手：提示點到能打的牌，他多半就知道能打了
		return !slices.ContainsFunc(touched, func(id int) bool { return s.playableNow(identOfCard(s.cards[id])) })
	}
	// 鎖手只看大家都知道的（被提示、被 Chop Move）：被 finesse 的牌他自己不一定知道，各家判斷會不一致
	if s.publicChop(next, nil) >= 0 || s.keepsChop(next) {
		return false
	}
	slot := s.anxietySlot(next)
	return slot < 0 || !s.playableNow(identOfCard(s.cards[s.hands[next][slot]]))
}

// feedSlot：棄牌換提示給鎖手的下一位時要棄的牌：已知垃圾、chop，我也鎖手時是最不可能 critical 的已提示牌。
func (s *state) feedSlot() int {
	if slot := s.trashSlot(false); slot >= 0 {
		return slot
	}
	if c := s.chop(s.me); c >= 0 {
		return slices.Index(s.hands[s.me], c)
	}
	slot, _ := s.lockedDiscard()
	return slot
}
