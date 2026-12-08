// Level 2（docs/level-2.mdx）中自成一塊的技巧：5 Stall、Wrong Prompt、finesse 對象讓給後一位（retryFinesse、passMeansMe）、
// Stomping on a Finesse。多重 prompt / finesse 本身在 connect.go。

package hgroup

import (
	"slices"

	"hanabi/game"
)

// fiveStallHints：Early Game 至少還有這麼多提示才用 5 Stall 代替棄牌。
var fiveStallHints = 1

// mustStall：給提示者這一手不能棄牌（提示滿 8、手牌全被拿到，或 Level 7 被 Scream / Shout Discard 叫到），只能給拖延提示。
// Level 9 起照 Stall Table：嚴重度 2 以上（另外包括 Double Discard Situation）。
func (s *state) mustStall(giver int) bool {
	if s.knows(lvStall) {
		return s.stallSeverity(giver) >= 2 || s.hints >= game.MaxHints
	}
	return s.hints >= game.MaxHints || s.chop(giver) < 0 || s.screamed(giver)
}

// fiveStall：數字 5 提示點到不在 chop 上的新的 5 時，可以當成 5 Stall（Level 2）。只重新點到舊的 5 是 tempo clue
// （這張能打），除非給提示者這一手不能棄牌（那只是拖延）：
// Early Game 中，或給提示者不能棄牌（提示滿 8、或手牌全被拿到）時，只是救下這些 5、拖延時間。
func (s *state) fiveStall(giver int, h game.Hint) bool {
	if !s.knows(lvFiveStall) || h.Kind != game.HintRank || h.Rank != game.MaxRank {
		return false
	}
	if s.knows(lvStall) {
		return s.stallSeverity(giver) >= 1 || s.hints >= game.MaxHints
	}
	return !s.midGame || s.hints >= game.MaxHints || s.chop(giver) < 0
}

// retryFinesse：被認為是 finesse 對象的人輪到了卻沒有盲打——他沒打，表示他看到別人的 finesse position 上
// 也有那張牌，所以是那個人（例如 AI-1 看到逆飛對象 AI-3 也有 g2 而不打，就是 AI-3）。把他排除後重新找連接牌，
// 補回對應的解讀，也重算我自己看得到焦點時的計畫（輪到我就寫下 finesse 筆記）。before 是推進前的解讀。
func (s *state) retryFinesse(rec *clueRec, e game.Event, played int, before, kept []cand) []cand {
	var lost []ident
	for _, c := range before {
		for _, d := range c.deps {
			if d.finesse && d.player == e.Player && d.card != played && s.playableNow(d.id) &&
				slices.Contains(s.hands[d.player], d.card) && !slices.ContainsFunc(kept, func(k cand) bool { return k.id == c.id }) {
				lost = append(lost, c.id)
			}
		}
	}
	if len(lost) == 0 {
		return kept
	}
	rec.passed = append(rec.passed, e.Player)
	rec.passSeq = append(rec.passSeq, s.seq)
	defer s.saveSim()()
	s.skipFinesse = rec.passed
	// 他沒盲打的那張不算「已經有人會打」（這個提示可能已把它記成被 finesse；別的提示的筆記不動）
	var skip []int
	for _, c := range before {
		for _, d := range c.deps {
			if d.finesse && d.player == e.Player {
				skip = append(skip, d.card)
			}
		}
	}
	s.skipCards = skip
	// 沒打的是我：我看得到焦點，我的計畫已把接收者那邊的連接牌記成被 finesse，但接收者角度的解讀不能靠它（那是我私下的推論）
	if e.Player == s.me {
		for _, d := range rec.plan {
			s.skipCards = append(s.skipCards, d.card)
			s.unclaimed = append(s.unclaimed, d.card)
		}
	}
	for _, id := range lost {
		deps, ok := s.connectRec(rec, rec.target, id)
		if !ok || len(deps) == 0 {
			continue
		}
		// 只補回「看得到另一位玩家的 finesse position 確實是那張」的解讀（他沒打最可能是看到了那張）；
		// 要靠接收者自己或我（看不到）的，不補——原文：那人沒盲打時，通常是另一種直接的解讀
		visible, selfOK, self := true, true, false
		for _, d := range deps {
			if d.player == rec.target {
				// 要接收者自己 self-prompt / self-finesse 的：只在其他解讀都不成立後才成立，放進 fallback
				// （例如「那張不是 prompt、改 finesse 別人」的解讀（reverseInsteadOfSelfPrompt）他沒打，重找就回到 self-prompt）
				self = true
				visible = false
				continue
			}
			if !d.finesse {
				continue
			}
			if t, ok := s.see(rec.target, d.card); !ok || t != d.id && d.layers == 0 || d.player == s.me {
				visible, selfOK = false, false
			}
		}
		switch {
		case visible:
			kept = append(kept, cand{id: id, deps: deps})
		case self && selfOK && !slices.ContainsFunc(rec.fallback, func(c cand) bool { return c.id == id && sameDeps(c.deps, deps) }):
			// 只差接收者自己的 Self-Finesse：原文 Self-Finesse「could be a Reverse Finesse … (At least, until the other player has
			// had a chance to blind-play the card.)」——他有機會盲打卻沒打，就輪到 Self-Finesse（放進 fallback，其他解讀都不成立後升格）。
			// 使用者回報 20261021-103315：m4 要 AI-2 盲打 m2、m3，AI-2 看到 AI-1 的 finesse position 是 m3 而只打了 m2；
			// 以前 AI-1 不補回「m3 是我的 Self-Finesse」，改升格成早已不成立的 b4
			rec.fallback = append(rec.fallback, cand{id: id, deps: deps})
		}
	}
	// 我的計畫（我看得到焦點）：只有在他的角度確實需要 finesse、而且他能看到的人裡只可能是我（或他自己）時，
	// 他沒打才代表「是我」——若他看得到連接牌已在別處（被提示 / 會被打），他不打另有理由
	if t, ok := s.see(s.me, rec.focus); ok && e.Player != s.me && slices.Contains(lost, t) && s.passMeansMe(rec, e.Player, t, s.onFinessePos(rec, before, e.Player, t)) {
		if deps, ok := s.connectRec(rec, s.me, t); ok {
			for _, d := range deps {
				if !slices.ContainsFunc(rec.plan, func(p dep) bool { return p.card == d.card }) && d.player != e.Player {
					s.markDep(rec, d)
				}
			}
			rec.plan = slices.DeleteFunc(deps, func(d dep) bool { return d.player == e.Player })
		}
	}
	return kept
}

// onFinessePos：解讀 t 要 p 盲打的牌，我看得到確實就是 t 需要的那張、是他在提示當下的 finesse position（沒有 layer）。
// Level 5 The Ambiguous Finesse 的前提是「兩人的 finesse position 都是那張」：他明明有卻不打，才表示他看到我也有；
// 我記的 finesse position 和他不同時，他不打另有原因。他的 finesse position 是能打的別張、後面藏著那張（Layered Finesse
// 的可能）也算：他看不到自己的牌，沒看到別人有那張就會盲打（使用者回報 20261202-151018 t4：AI-2 的 finesse position 是 B1、
// 後面是 Y1，AI-3 的是 Y1；AI-2 沒盲打，AI-3 以前不認為是自己）。
func (s *state) onFinessePos(rec *clueRec, cs []cand, p int, t ident) bool {
	for _, c := range cs {
		if c.id != t {
			continue
		}
		for _, d := range c.deps {
			if d.player == p && d.finesse {
				if rec.fpAt == nil || d.card != rec.fpAt[p] {
					continue
				}
				if x, ok := s.see(s.me, d.card); ok && x == d.id && d.layers == 0 || ok && d.layers > 0 {
					return true
				}
			}
		}
	}
	return false
}

// passMeansMe：從沒盲打的 p 的角度（不跳過他自己）找 t 的連接時，需要的 finesse 落在他自己或我身上。
// Level 2 只處理「他在給提示者與接收者之間、我在接收者之後」：他沒打，是因為看到我可能被逆飛。
// Level 5 The Ambiguous Finesse / Urgency Principle：其他位置也一樣——他看得到我的 finesse position 上有那張而不打，
// 就是我（大家都會儘快盲打，他不打就表示不是他）；但只限他的角度確實落在我身上，而且他的 finesse position
// 確實是那張（exact，原文的例子是兩人都有）。
func (s *state) passMeansMe(rec *clueRec, p int, t ident, exact bool) bool {
	pos := func(q int) int { return (q - rec.giver + s.n) % s.n }
	reverse := pos(p) < pos(rec.target) && pos(rec.target) < pos(s.me)
	// 提示之後有人打錯：What to Do After a Strike 會重置相關的筆記，他沒盲打可能只是因為這樣（自我對局 seed 948）
	if !reverse && !(s.knows(lvUrgency) && exact && !rec.struck) {
		return false
	}
	// 從他的角度這可能是 save clue（例如他看不到自己手上的另一張 2，以為 chop 上的 2 是 2 Save）：
	// save clue 不會讓人盲打，他不打不代表是我
	if rec.saveView != nil && rec.saveView[p] {
		return false
	}
	defer s.saveSim()()
	s.skipFinesse = nil // 他自己不跳過；他沒打的那張仍不算「已經有人會打」（skipCards 保留）
	s.assumeMine = !reverse
	deps, ok := s.connectRec(rec, p, t)
	if !ok {
		return false
	}
	for _, d := range deps {
		if d.finesse && (d.player == s.me || reverse && d.player == p) {
			return true
		}
	}
	return false
}

// wrongPrompt：player 打錯的 card，從他自己的角度看，是某次提示要 prompt 的已提示牌時（Level 2 The Wrong Prompt），
// 大家都看得出來：給提示者其實是要 finesse 他在提示當下 finesse position 上的牌。
// 在 checkDeps 之前呼叫：把那次提示的 prompt 改成 finesse 那張牌，並回傳那張牌與它可能的牌面。
func (s *state) wrongPrompt(player, card int) (fp int, ids idSet, rec *clueRec) {
	for i := len(s.recs) - 1; i >= 0; i-- {
		rec := s.recs[i]
		if rec.fpAt == nil {
			continue
		}
		fp := rec.fpAt[player]
		if fp < 0 || !slices.Contains(s.hands[player], fp) || s.notes[fp].clued {
			continue
		}
		var targets []ident
		for _, c := range rec.cands {
			targets = append(targets, c.id)
		}
		if t, ok := s.see(s.me, rec.focus); ok {
			targets = append(targets, t)
		}
		var ids idSet
		// 已經記下的 prompt（我看得到焦點時的計畫，或接收者角度的解讀）
		for _, ds := range append([][]dep{rec.plan}, depsOf(rec.cands)...) {
			for _, d := range ds {
				if d.card == card && !d.finesse && s.playableNow(d.id) {
					ids |= setOf(d.id)
				}
			}
		}
		// 從打錯的人自己的角度推（旁觀者看得到那張不是連接牌，但他自己看不到）
		for _, t := range targets {
			deps, ok := s.connectRec(rec, player, t)
			if !ok {
				continue
			}
			for _, d := range deps {
				if d.card == card && !d.finesse && s.playableNow(d.id) {
					ids |= setOf(d.id)
				}
			}
		}
		if ids == 0 {
			continue
		}
		conv := func(ds []dep) {
			for j, d := range ds {
				if d.card == card && !d.finesse {
					ds[j] = dep{player: player, card: fp, id: d.id, finesse: true}
				}
			}
		}
		for _, c := range rec.cands {
			conv(c.deps)
		}
		conv(rec.plan)
		return fp, ids, rec
	}
	return -1, 0, nil
}

// applyWrongPrompt：打錯的人提示當下 finesse position 上的牌就是原本要 prompt 的那張，他下一手盲打。
// 這是大家都看得懂的失誤，不用像一般打錯那樣重置筆記。
func (s *state) applyWrongPrompt(fp int, ids idSet, rec *clueRec) {
	n := s.notes[fp]
	if p := n.poss & ids; p != 0 {
		n.poss = p
	}
	s.got(fp, rec.giver)
	n.finessed, n.willPlay, n.finRec = true, true, rec
	rec.changed = append(rec.changed, fp)
}

// stomps：提示點到某張「某個提示的可能解讀裡要被 finesse 盲打」的牌（Level 2 Stomping on a Finesse：
// 直接提示本來就會被盲打的牌，浪費一個提示）。例如我收到的提示可能是 Reverse Finesse 下一位，
// 我就該等他盲打，不是直接提示他那張。
// 只看我是接收者、看不到焦點牌的提示（看得到時，計畫裡的 finesse 牌已經記成被 finesse，不會是新牌）。
// Level 5：Layered / Hidden Finesse 真正要盲打的牌在 layer 後面，也不能直接提示它（What's Hidden? 挑戰題）。
// 焦點是這個牌面時同時可能是 save clue 的解讀不算：可能是 save clue 的提示不會讓人盲打（看得到焦點的人
// 也分不出是救還是要 finesse），沒有 finesse 可以踩（使用者回報 20261109-121725 t11：「2」救 AI-1 chop 上的 W2，
// AI-1 看不到，以為可能是 Y2、要 Reverse Finesse AI-2 的 Y1，就不肯用「1」直接提示 Y1）。
// 只在 Lv5 起（和 Stomping 算誤導同一級）：Lv2–4 套用時 3 人局 3000 局 -0.02–0.07、閃電略增（原因還沒查），Lv5 起持平。
func (s *state) stomps(touched []int) bool {
	for _, rec := range s.recs {
		// Level 5：我看得到焦點、照實際牌面的計畫是 Layered Finesse 時，layer 後面那張真正的牌也已經有人會打——只有第一張
		// （layer）被記成被 finesse，那張沒被拿到，直接提示它就踩到這個 finesse：盲打的人打出 layer 後會跳過它、盲打下一張
		// （使用者回報 20261113-172152：t11 AI-2 用綠色點使用者的 G3、Layered Finesse AI-1 的 R3 → G2，t12 AI-3 又用綠色直接點
		// AI-1 的 G2）。只看我自己的計畫：接收者角度的解讀只是猜測，擴大到它們會擋掉正常的提示
		if !rec.bluff {
			for _, d := range rec.plan {
				if !d.finesse || d.layers == 0 || d.player == s.me {
					continue
				}
				cards := s.depCards(d)
				if last := cards[len(cards)-1]; !s.notes[last].clued && slices.Contains(touched, last) {
					return true
				}
				// 點到別人手上同一個牌面的另一張也一樣：盲打的人照樣會一路盲打到 layer 後面那張，點到的這張就成了重複
				// （使用者回報 20261208-161632 t2：「3」點 AI-3 的 R3，AI-2 的 R1 是 finesse、R2 藏在 G1、W1 兩個 layer 後面；
				// AI-1 用紅色點使用者的 R2，大家仍以為 AI-2 被 Double Finesse 了 R2，把紅色讀成 R4 / R5，AI-2 也照樣繼續盲打）
				if slices.ContainsFunc(touched, func(id int) bool {
					t, ok := s.see(s.me, id)
					return ok && t == d.id && !s.notes[id].clued
				}) {
					return true
				}
			}
		}
		if rec.target != s.me {
			continue
		}
		for _, c := range rec.cands {
			if s.knows(lvLayeredFinesse) && !c.save && slices.ContainsFunc(rec.cands, func(o cand) bool { return o.save && o.id == c.id }) {
				continue
			}
			for _, d := range c.deps {
				if (d.finesse || d.layers > 0) && d.player != s.me && slices.ContainsFunc(s.depCards(d), func(id int) bool {
					return !s.notes[id].clued && slices.Contains(touched, id)
				}) {
					return true
				}
			}
		}
	}
	return false
}

// deferMyPrompt：我看得到焦點、我不是接收者也不是給提示者，照 Prompts > Finesses 計畫要 prompt 我自己看不到的已提示牌，
// 但我之後才輪到的另一位（不是接收者）finesse position 上看得到正好就是那張。Prompts > Finesses 是第一人稱的規則
// （原文 Beginner's Guide：在「打自己已提示的牌」與「盲打自己的 finesse position」之間選前者）：給提示者和那位都看得到我的牌，
// 我的牌不是那張時，給提示者要的就是 finesse 他，他也會照 finesse 找到自己而盲打。所以我先不打、等他行動——他盲打出那張，
// 就不是 prompt 我（計畫照新的煙火重算）；他沒打（他看到我的牌就是那張），才把我那張記成被 prompt（checkDeps）。
// 回傳要等的玩家，不必等時 -1。等的期間不寫「他被 finesse」的筆記：那只是猜測，寫了會依 Good Touch 把我那張的那個牌面排除。
// 和接收者的 reverseInsteadOfSelfPrompt 同一個道理（使用者回報 20261111-151842 t47：使用者用綠色點 AI-1 的 G2，
// AI-2 被救下的「G1 或 G4」實際是 G4，AI-3 的 finesse position 是 G1；AI-2 以前照 prompt 打出而打錯）。
// 其他人照 mayDeferPrompt 不把我這段等待當成沒接 prompt。
// Rainbow 的 Free Choice Prompt 不等：給提示者有 Free Choice 而選了和我那張相同的顏色，就是 prompt 我（freeChoice.prompts；
// 使用者回報 20261117-083325 t45：使用者用紅色點 AI-2 的 M4，綠色、白色也只點到它，AI-1 被紅色點過的 M1 卻等
// finesse position 是 M1 的 AI-3 而棄牌）。
func (s *state) deferMyPrompt(giver, R, focus int, t ident, plan []dep, free freeChoice) int {
	if !s.knows(lvReverseFinesse) || giver == s.me || R == s.me {
		return -1
	}
	var mine []ident
	for _, d := range plan {
		if d.player == s.me && !d.finesse && !free.prompts(s.notes[d.card]) {
			mine = append(mine, d.id)
		}
	}
	if len(mine) == 0 {
		return -1
	}
	// 不必另外找出「換成他之後」的完整計畫：我那張可能就變成下一張（例如 prompt 我當 Y3、再 self-finesse 我當 Y4，
	// 實際是 finesse 他的 Y3、prompt 我當 Y4），等他行動後照新的煙火重算即可（使用者回報 20261112-100206 t23）
	pos := func(p int) int { return (p - giver + s.n) % s.n }
	for q := range s.n {
		if q == s.me || q == giver || pos(q) <= pos(s.me) {
			continue
		}
		if fp := s.finesseSlot(q, nil); fp >= 0 {
			if u, ok := s.see(s.me, fp); ok && slices.Contains(mine, u) {
				return q
			}
		}
	}
	return -1
}
