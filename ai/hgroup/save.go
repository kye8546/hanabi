// 救 chop：哪些牌必須保留（needsSave）、下一位要棄掉它們時怎麼處理（urgentSave），以及相關的取捨。

package hgroup

import (
	"slices"

	"hanabi/game"
)

// needsSave：（我看得到的）這張 chop 牌依 Save Principle 不能被棄掉。
func (s *state) needsSave(p, id int) bool {
	t := identOfCard(s.cards[id])
	if s.trash(t) || s.gottenAs(s.me, s.me, t, id) || s.tooLateToSave(p, t) {
		return false
	}
	switch {
	case t.rank() == 5, s.critical(t):
		return true
	case t.rank() == 2:
		return !s.twoVisible(s.me, s.me, p, id, t)
	}
	// 唯一一張看得到的可打牌。但我手上有已提示、不確定的牌可能就是它時，它不一定唯一，
	// 我去救還可能造成重複（Level 12 Duplication Responsibility：「The same general concept
	// also applies to cluing playable cards on chop」），交給別人
	if s.maybeMine(t) {
		return false
	}
	if deps, ok := s.connect(s.me, s.me, p, id, t); ok && len(deps) == 0 {
		for q, h := range s.hands {
			for _, o := range h {
				if q != s.me && o != id && identOfCard(s.cards[o]) == t {
					return false
				}
			}
		}
		return true
	}
	return false
}

// tooLateToSave：牌堆已空的最後一輪，p 最多只剩一回合：他已經沒有回合，或 t 中間缺的牌比他之前的回合（含我這手）還多、
// 輪到他時不可能接上，救了也打不出來（常識，所有等級）。以前照樣救，例如藍色還沒開始時花最後一個提示救下一位的 B4，
// 自己確定能打的 G5 沒打到。
func (s *state) tooLateToSave(p int, t ident) bool {
	if s.deck > 0 || s.final < 0 {
		return false
	}
	d := (p - s.me + s.n) % s.n
	return d >= s.final || int(t.rank()-s.stacks[t.color()])-1 > d
}

// saveIsOthersJob：要救的 t 可能和我手上不確定的已提示牌重複（`maybeMine`），交給別人決定（Level 12 Duplication
// Responsibility 第一段：手上有已提示的 2 的人不該負責救 2，以免違反 Good Touch；他看得到我那張，多半根本不用救）：
//   - 在 R 行動前還有別人手上可能重複的已提示牌比我少：交給他救；
//   - 另有一位（不是 R）手上沒有可能是 t 的已提示牌：他看得到我的牌和那張 chop，對這件事是全知的，讓他判斷。
//     他在 R 之後才行動也一樣：冒違反 Good Touch 的風險做 2 Save 不算 Early Game 必須做的事（使用者的判斷），
//     我照一般流程給別的提示或棄牌，R 先棄掉它（不是 critical，還有另一張）也可接受。
//     2 人局沒有這樣的人，照救。critical 的 t 不會走到這裡（看得到最後一張時，我的牌就不會是它）。
func (s *state) saveIsOthersJob(R int, t ident) bool {
	if !s.maybeMine(t) {
		return false
	}
	matching := func(p int) int {
		c := 0
		for _, id := range s.hands[p] {
			if !s.gotten(id) {
				continue
			}
			if p == s.me && s.myPoss(id).has(t) || p != s.me && s.notes[id].poss.has(t) {
				c++
			}
		}
		return c
	}
	mine := matching(s.me)
	for k := 1; (s.me+k)%s.n != R; k++ {
		q := (s.me + k) % s.n
		m := matching(q)
		// Level 12：一樣多時，提示資訊比較不明確（每張是 t 的機率比較低）的人負責（原文 Example 5：兩張藍牌各 1/9、
		// 兩張 2 各 1/8 時由藍牌那位救）；機率也一樣時誰救都可以，我就救
		if m < mine || m == mine && s.knows(lvDupResponsibility) && s.dupChance(q, t) < s.dupChance(s.me, t) {
			return true
		}
	}
	for q := range s.n {
		if q != s.me && q != R && matching(q) == 0 {
			return true
		}
	}
	return false
}

// dupChance：從 p 自己的角度，他手上已被拿到、可能是 t 的牌合起來是 t 的機率（每張照還下落不明的張數算，加總）。
// Level 12 Duplication Responsibility：可能重複的張數一樣多時，比這個值。
func (s *state) dupChance(p int, t ident) float64 {
	sum := 0.0
	for _, id := range s.hands[p] {
		if !s.gotten(id) {
			continue
		}
		poss := s.notes[id].poss
		if p == s.me {
			poss = s.myPoss(id)
		}
		if !poss.has(t) {
			continue
		}
		total := 0
		for _, u := range poss.list() {
			total += max(s.remainingFor(p, u), 0)
		}
		if total > 0 {
			sum += float64(max(s.remainingFor(p, t), 0)) / float64(total)
		}
	}
	return sum
}

// saveWeight：必須保留的牌有多重要（critical / 5 > 2 > 其他，例如唯一看得到的可打牌）。
func (s *state) saveWeight(id int) int {
	t := identOfCard(s.cards[id])
	switch {
	case s.critical(t) || t.rank() == game.MaxRank:
		return 3
	case t.rank() == 2:
		return 2
	}
	return 1
}

// willPlay：p 自己知道手上有牌可打（下一回合不會棄牌）。
// 只要等我這一手就會被排除的解讀（需要我盲打、但我知道不是 finesse）不算，
// 因為輪到 p 之前我已經用行動證明了。
func (s *state) willPlay(p int) bool {
	if s.posWillRespond(p) {
		return true // Level 8：他會回應 Positional Discard / Misplay，盲打那個位置的牌
	}
	for _, id := range s.hands[p] {
		if s.notes[id].bad {
			continue
		}
		poss := s.notes[id].poss
		// 被拿到的牌依 Good Touch 不是垃圾：已經打出的牌面（例如我剛模擬打出的 b4）他會排除
		if q := poss & s.useful(); s.gotten(id) && q != 0 {
			poss = q
		}
		for _, rec := range s.recs {
			if rec.focus != id {
				continue
			}
			var u idSet
			for _, c := range rec.cands {
				if !s.failsOnMyTurn(rec, c) {
					u |= setOf(c.id)
				}
			}
			if poss&u != 0 {
				poss &= u
			}
		}
		all := poss != 0
		for _, i := range poss.list() {
			all = all && s.playableNow(i)
		}
		if all {
			return true
		}
	}
	return false
}

// keepsChop：p 下一手不會棄 chop——他知道手上有牌可打（willPlay），或有大家都知道是垃圾的牌（會先棄它，
// 例如藍色全打出後他那幾張已提示的藍牌）。
func (s *state) keepsChop(p int) bool {
	if s.willPlay(p) {
		return true
	}
	for _, id := range s.hands[p] {
		n := s.notes[id]
		if n.bad || s.gotten(id) && n.poss != 0 && n.poss&s.useful() == 0 {
			return true
		}
	}
	return false
}

// nextDiscardsSave：下一位 chop 上有必須保留的牌，而他下一手會棄 chop（不知道有牌可打，也沒有已知垃圾）。
func (s *state) nextDiscardsSave() bool {
	next := (s.me + 1) % s.n
	chop := s.chop(next)
	return chop >= 0 && s.needsSave(next, chop) && !s.keepsChop(next)
}

// failsOnMyTurn：這個解讀需要我現在盲打（finesse），但我推論出的計畫裡沒有，我不會打，它就會被排除。
func (s *state) failsOnMyTurn(rec *clueRec, c cand) bool {
	for _, d := range c.deps {
		if d.finesse && d.player == s.me && s.playableNow(d.id) &&
			!slices.ContainsFunc(rec.plan, func(p dep) bool { return p.card == d.card }) {
			return true
		}
	}
	return false
}

// urgentSave：下一位玩家 chop 上有必須保留的牌、而他沒有牌可打、也沒有已知垃圾可棄（會棄 chop）時，現在就處理。
// 能讓他下一手就打牌（直接提示、prompt 或 finesse 他）就優先給（Give Play Clues Over Save Clues：讓他忙著打牌就不會棄 chop），
// 否則救 chop。
// trust 為 true 時，Early Game 中相信下一位會先給提示而不棄牌。
func (s *state) urgentSave(evs []clueEval, hints int, trust bool) (game.Action, string, bool) {
	next := (s.me + 1) % s.n
	chop := s.chop(next)
	if chop < 0 || !s.needsSave(next, chop) || s.keepsChop(next) || trust && s.nextWillClue(next, hints, nil) ||
		s.playLetsNextPlay(next) {
		return game.Action{}, "", false
	}
	// 我用掉最後一個提示後，後面某位的 chop 就沒人能救了，而那張比下一位的 chop 更重要（例如 critical 對上
	// 唯一看得到的可打牌）：改救他，讓下一位棄比較不重要的牌
	laterFirst := func(ev clueEval) (game.Action, bool) {
		p, ok := s.doomsLaterChop(ev, hints)
		if !ok || s.saveWeight(s.chop(p)) <= s.saveWeight(chop) {
			return game.Action{}, false
		}
		pc := s.chop(p)
		sv, ok := best(evs, func(e clueEval) bool {
			return e.target == p && (e.focus == pc && (e.kind == kindPlay || e.kind == kindSave) || s.cmSave(evs, e))
		})
		return sv.act, ok
	}
	const laterWhy = "救後面玩家更重要的 chop：只剩一個提示，救下一位的 chop 會讓他的沒人能救"
	if ev, ok := best(evs, func(e clueEval) bool { return e.kind == kindPlay && e.nextPlays }); ok {
		if a, ok := laterFirst(ev); ok {
			return a, laterWhy, true
		}
		return ev.act, "下一位的 chop 需要救，先給讓他下一手就打牌的 play clue（Play Clue 優先於 Save Clue）", true
	}
	// Level 7 The Shout Discard Chop Move：手上有大家都知道能打的牌和沒用的牌時，棄掉沒用的牌就能 Chop Move 他的 chop，不花提示
	// （提示 0 個時由 stepEmergencyDiscard 處理，那時 Generation Discard 優先）
	if slot := s.shoutSave(hints); slot >= 0 && hints > 0 && shoutOverClue {
		return game.Discard(slot), "Shout Discard Chop Move：不打能打的牌、棄已知垃圾，要下一位 Chop Move 他 chop 上必須保留的牌", true
	}
	// Level 14 Trash Order Chop Move：手上有兩張以上的已知垃圾時，棄第二張就能 Chop Move 他的 chop，不花提示
	if slot, _ := s.trashOrderChopMove(next); slot >= 0 && hints > 0 {
		return game.Discard(slot), tocmWhy, true
	}
	saves := func(e clueEval) bool {
		return e.target == next && (e.focus == chop && (e.kind == kindPlay || e.kind == kindSave) || s.cmSave(evs, e))
	}
	ev, ok := best(evs, saves)
	if !ok {
		return game.Action{}, "", false
	}
	// 救了之後他的新 chop 也是必須保留的牌（他沒牌可打，下一手就棄它），而另一個救法連那張一起保住：改給那個
	// （策略，不是慣例。使用者回報 20261030-111700 t44：白色救下 W4、W5，新 chop 是 G5，使用者接著棄掉；
	// 「5」的 5's Chop Move 保住 W5、G5，又 Chop Move chop 上的 W4，新 chop 是垃圾。白色因為 W4 之後會打出而分數較高）
	exposes := func(e clueEval) bool {
		if e.nextPlays {
			return false // 他下一手打牌、不棄 chop，新 chop 上的牌之後還有機會救
		}
		nc := s.chopAfter(next, append(slices.Clone(e.touched), e.cm...))
		return nc >= 0 && s.needsSave(next, nc)
	}
	if exposes(ev) {
		if alt, ok := best(evs, func(e clueEval) bool { return saves(e) && !e.misleads && !exposes(e) }); ok {
			ev = alt
		}
	}
	if a, ok := laterFirst(ev); ok {
		return a, laterWhy, true
	}
	// 救他會用掉最後一個提示、讓後面某位一樣重要的 chop 沒人能救，而我有確定能打的牌、他手上這個提示又有好的提示可給
	// （救那位的 chop 或 play clue）：先打牌、把提示留給他——他會去給提示，不會棄 chop，之後還有人能救他的
	// （使用者回報 20261202-100149 t30：AI-1 用最後一個提示救 AI-2 chop 上的 K4，AI-3 chop 上的 K5 就沒人能救；
	// 打出 B4 的話 AI-2 會用「5」救 K5，之後使用者還能救 K4）
	if _, ok := s.doomsLaterChop(ev, hints); ok && s.bestPlay() >= 0 && s.nextHasRealClue(next, hints, nil) {
		return game.Action{}, "", false
	}
	// 救了之後他的新 chop 是更重要的牌（例如 5），而他仍然沒牌可打：救這張只會讓他改棄那張，不救，讓他棄比較不重要的 chop。
	// 我本來就要給提示時（沒有確定能打的牌），改成保護那張更重要的牌（不動到 chop，例如 5 Stall）——否則之後的 save clue
	// 那一步會去救 chop。我有牌可打就先打：這個保護免不了他棄 chop，那張要等他棄掉 chop 後才到 chop 上，
	// 他再行動前其他人都還有回合救它（使用者回報 20261028-150901 t2：AI-1 不打確定的 G1，先用「5」保護 AI-2 chop 後面的
	// B5、R5，晚點等 B5 到 chop 上再救一樣點得到兩張 5）
	if nc := s.chopAfter(next, append(slices.Clone(ev.touched), ev.cm...)); nc >= 0 && s.needsSave(next, nc) && s.saveWeight(nc) > s.saveWeight(chop) {
		if s.bestPlay() >= 0 {
			return game.Action{}, "", false
		}
		if pv, ok := best(evs, func(e clueEval) bool {
			return e.covers(next, nc) && !e.covers(next, chop) &&
				(e.kind == kindSave || e.kind == kindStall || e.kind == kindPlay || e.kind == kindChopMove && e.cmWaste == 0) && !e.misleads
		}); ok {
			return pv.act, "下一位的 chop 後面是更重要的牌，救 chop 只會讓他改棄那張：先保護那張", true
		}
		return game.Action{}, "", false
	}
	if ev.kind == kindChopMove {
		return ev.act, "緊急救下一位的 chop（" + cmNames[ev.cmKind] + "）", true
	}
	return ev.act, "緊急救下一位的 chop", true
}

// playLetsNextPlay：我打出確定能打的牌之後，下一位（或傳入的其他玩家）就會知道他有牌可打（例如他的 delayed play clue 正等我這張），
// 他也就不會棄 chop，不必花提示救。
// 我手上有該盲打的 finesse 牌時，這一手打的是它（Finesse Urgency），不是 bestPlay 那張（使用者回報 20261027-170823 t27：
// AI-2 以為打出 B4 就讓使用者知道 B5 能打，實際卻先盲打 R4，使用者棄掉 chop 上的 G5）。
func (s *state) playLetsNextPlay(next int) bool {
	return s.afterMyPlay(func() bool { return s.willPlay(next) })
}

// afterMyPlay：假設我這一手打出要打的牌（該盲打的 finesse 牌優先，否則 bestPlay；要確定是哪張）之後的煙火，回傳 f 的結果；
// 沒有確定能打的牌時回傳 false。
func (s *state) afterMyPlay(f func() bool) bool {
	id := -1
	if ids := s.blindPlayOrder(); len(ids) > 0 {
		id = ids[0]
	} else if slot := s.bestPlay(); slot >= 0 {
		id = s.hands[s.me][slot]
	}
	if id < 0 {
		return false
	}
	t, ok := s.myPoss(id).single()
	if !ok {
		return false
	}
	old := s.stacks[t.color()]
	s.stacks[t.color()] = t.rank()
	defer func() { s.stacks[t.color()] = old }()
	return f()
}

// nextWillClue：Early Game 中，大家棄牌前一定先給完所有 play / save clue（The Early Game），
// 所以下一位只要還有提示可給我看得到的其他玩家，就不會棄牌，不用急著救他的 chop。
// 他要給得出不違反 Good Touch 的提示才算；used 是已經（被我）提示掉的牌，不算。
func (s *state) nextWillClue(next, hints int, used []int) bool {
	if s.midGame || hints <= 0 {
		return false
	}
	for p := range s.n {
		if p == s.me || p == next {
			continue
		}
		for _, id := range s.hands[p] {
			if slices.Contains(used, id) {
				continue
			}
			if t := identOfCard(s.cards[id]); !s.gotten(id) && s.playableNow(t) &&
				!s.gottenAs(s.me, s.me, t, id) && s.cleanClueFor(p, id) {
				return true // 有不違反 Good Touch 的 play clue 可給
			}
		}
		if ch := s.chop(p); ch >= 0 && !slices.Contains(used, ch) && s.needsSave(p, ch) {
			return true // 有 save clue 可給
		}
		// Level 9 Early Game 5 Stalls：還沒有人做過 5 Stall 時，全隊必須做一次（給我的不算，Permission to Discard）
		if s.knows(lvStall) && !s.stalled5 && s.fiveStallTarget(p, used) >= 0 {
			return true
		}
	}
	return false
}

// doomsLaterChop：ev 會用掉最後一個提示，而之後某位玩家（不是下一位，下一位由 urgentSave 處理）
// chop 上有必須保留的牌、他又沒牌可打；在他之前的玩家都會打牌（不會棄牌換回提示），
// 最後一位也就拿不到提示去救他。回傳那位玩家。
func (s *state) doomsLaterChop(ev clueEval, hints int) (int, bool) {
	if hints > 1 {
		return 0, false
	}
	for k := 2; k < s.n; k++ {
		p := (s.me + k) % s.n
		chop := s.chop(p)
		// 他不棄 chop 只因為手上有被 finesse 的牌、而他前一位不知道那張被 finesse（他是那個提示的接收者，看不到焦點）：
		// 提示歸零時前一位會以為他要棄 chop 而 Scream Discard，賠上自己的 chop（使用者回報 20261124-171446 t14：
		// AI-1 用最後一個提示給使用者不急的「4」，AI-2 分不出綠色是 G3 還是 Reverse Finesse AI-3 的 G4，Scream 棄掉 R5）
		if chop < 0 || !s.needsSave(p, chop) || s.keepsChop(p) && !s.mayScreamAt((p+s.n-1)%s.n, p) || ev.covers(p, chop) {
			continue
		}
		if s.playsOnTurn(ev, p) {
			// 這個提示讓他輪到時就打牌，那一手不會棄 chop（使用者回報 20261112-123423 t46：「3」讓 AI-3 打出 R3，
			// 以前以為用掉最後一個提示後他會棄掉 chop 上的 R5，改給只點到垃圾 B2 的 Trash Chop Move，R3 晚了好幾回合）。
			// 要他盲打 / 被 prompt 現在就能打的連接牌也一樣（使用者回報 20261201-155350 t44：「3」點 AI-2 的 W3、finesse AI-1 的 W2，
			// 以前以為 AI-1 會棄掉 chop 上的 W5，改用「5」救它，少打兩張）
			continue
		}
		regen := false
		for j := 1; j < k-1; j++ {
			// 這個提示讓中間那位輪到時就打牌，他那一手不會棄牌換回提示（使用者回報 20261201-124441 t26：AI-1 用最後一個
			// 提示讓 AI-2 打出 K2，AI-3 拿不到提示，使用者 chop 上的 K5 輪到他之前沒人能救；以前以為 AI-2 沒牌可打、會棄牌）
			if q := (s.me + j) % s.n; !s.willPlay(q) && !s.playsOnTurn(ev, q) {
				regen = true // 他可能棄牌換回提示，讓後面的人去救
			}
		}
		if regen {
			continue
		}
		// 他前一位不打牌就會棄牌換回提示：輪到他時有一個提示，他有好的提示可給（play clue 或救別人的 chop）就不會棄 chop
		if q := (s.me + k - 1) % s.n; !s.willPlay(q) && !s.playsOnTurn(ev, q) &&
			s.nextHasRealClue(p, 1, append(slices.Clone(ev.touched), ev.cm...)) {
			continue
		}
		return p, true
	}
	return 0, false
}

// playsOnTurn：給了 ev 之後，q 輪到時會打牌——他是接收者、輪到時就知道能打，或計畫要他打（盲打 / prompt）現在就能打的連接牌。
func (s *state) playsOnTurn(ev clueEval, q int) bool {
	return ev.target == q && ev.targetPlays || slices.ContainsFunc(ev.plan, func(d dep) bool { return d.player == q && s.playableNow(d.id) })
}

// mayScreamAt（Level 7）：q 會不會以為 p 下一手要棄 chop——p 不棄 chop 只因為手上有被 finesse、q 卻不知道的牌（knowsFinessed）。
func (s *state) mayScreamAt(q, p int) bool {
	if !s.knows(lvScream) || q == s.me {
		return false
	}
	saved := map[int]*note{}
	for _, id := range s.hands[p] {
		if n := s.notes[id]; n.finessed && !n.clued && !s.knowsFinessed(q, id) {
			saved[id] = n
			s.notes[id] = &note{giver: -1, start: n.start, drawn: n.drawn, cm: n.cm, explicit: n.explicit, poss: n.explicit}
		}
	}
	if len(saved) == 0 {
		return false
	}
	defer func() {
		for id, n := range saved {
			s.notes[id] = n
		}
	}()
	return !s.keepsChop(p)
}

// cleanClueFor：有沒有一個顏色或數字提示能點到 p 的牌 id，而且點到的新牌都不違反 Good Touch
// （不是垃圾、彼此不重複、別處也沒被拿到，也不可能和我手上不確定的已提示牌重複——使用者回報 20261016-164435 t2：
// 我被「1」點到的牌可能是 w1 或 g1，下一位看得到它，不一定能給點到使用者 w1、g1 的「1」）。
// 焦點也必須是那張牌（點到 chop 時焦點在 chop；否則是最左邊的新牌），否則對方不會打它。
func (s *state) cleanClueFor(p, id int) bool {
	c := s.cards[id]
	chop := s.chop(p)
	hs := []game.Hint{{Kind: game.HintRank, Rank: c.Rank}}
	for _, col := range s.colors {
		if col != game.Rainbow && (col == c.Color || c.Color == game.Rainbow) {
			hs = append(hs, game.Hint{Kind: game.HintColor, Color: col})
		}
	}
	for _, h := range hs {
		ok := true
		var seen idSet
		focus := -1
		for _, o := range s.hands[p] {
			if s.gotten(o) || !h.Matches(s.cards[o]) {
				continue
			}
			if focus < 0 || o == chop {
				focus = o
			}
			t := identOfCard(s.cards[o])
			if s.trash(t) || seen.has(t) || s.gottenAs(s.me, s.me, t, o) || s.maybeMine(t) {
				ok = false // 可能和我手上不確定的已提示牌重複：他看得到我那張，不一定會給
			}
			seen |= setOf(t)
		}
		if ok && focus == id {
			return true
		}
	}
	return false
}

// starvesLockedNext：ev 用掉最後一個提示，而下一位手牌全被拿到（沒有 chop）、又沒牌可打：
// 他沒提示可給、也不能棄 chop，只能棄一張已被提示的牌。除非 ev 正好讓他下一手打牌，否則不給，
// 留給我棄牌把提示換回來（讓他能拖延）。
func (s *state) starvesLockedNext(ev clueEval, hints int) bool {
	next := (s.me + 1) % s.n
	if hints > 1 || s.chop(next) >= 0 || s.keepsChop(next) || ev.nextPlays || s.chop(s.me) < 0 {
		return false
	}
	return true
}

// takesNextsClue：下一位的 chop 需要救、原本相信他會先給提示（所以沒救），
// 但我給 ev 之後他就沒提示可給了（提示被我用掉，或提示數歸零），而 ev 本身也沒有讓他打牌或救他的 chop。
func (s *state) takesNextsClue(ev clueEval, hints int) bool {
	next := (s.me + 1) % s.n
	chop := s.chop(next)
	if chop < 0 || !s.needsSave(next, chop) || s.keepsChop(next) || !s.nextWillClue(next, hints, nil) {
		return false
	}
	if ev.nextPlays || ev.covers(next, chop) {
		return false
	}
	// 我的提示要人打出的連接牌（prompt / finesse，含 layer）他也不能再提示了（那是 Stomping on a Finesse）。
	// 使用者回報 20261020-154633 t3：AI-2 以為使用者會去提示 AI-1 能打的 b1，就給使用者「2」要 AI-1 Reverse Finesse 那張 b1，
	// 使用者得等、又沒別的提示可給，只好棄掉 chop 上的 g5
	used := slices.Clone(ev.touched)
	for _, d := range ev.plan {
		used = append(used, s.depCards(d)...)
	}
	return !s.nextWillClue(next, hints-1, used)
}

// exposesNextChop：play clue e 讓下一位的新 chop 落在必須保留的牌上、他又不能立刻打牌（clueEval.exposesNext），
// 而他也沒有確實能給的提示（nextHasRealClue）——他下一手很可能就棄掉那張牌，不給這個提示，改給別的
// （例如讓他下一手打牌的 Tempo Clue Chop Move）。使用者回報 20261021-180705 t21：AI-2 的綠色點到使用者 chop 上的 g3，
// chop 移到 b5，使用者沒牌可打、手上的藍牌可能是 b4 而不能提示 AI-2 的 b4，只好棄掉 b5；「4」能讓他打出 b4。
// 使用者的判斷：只要能確保他下一手不會棄 chop（他真的有提示可給別人），這樣提示也無妨。
func (s *state) exposesNextChop(e clueEval, hints int) bool {
	if !e.exposesNext {
		return false
	}
	used := slices.Clone(e.touched)
	for _, d := range e.plan {
		used = append(used, s.depCards(d)...)
	}
	return !s.nextHasRealClue((s.me+1)%s.n, hints-1, used)
}

// exposesLaterChop：play clue e 用掉最後一個提示，讓接收者（不是下一位）的新 chop 落在必須保留的牌上、他又不能立刻打牌
// （clueEval.exposesLate）；在他之前的玩家拿不到提示救他（和 doomsLaterChop 一樣：中間的人都會打牌、不會棄牌換回提示），
// 他下一手就會棄掉那張牌。使用者回報 20261110-151502 t22：AI-1 用最後一個提示讓 AI-3 的 W4 等著打，
// AI-3 的 chop 移到 R5，AI-2 沒提示可救，t24 AI-3 棄掉 R5。
func (s *state) exposesLaterChop(e clueEval, hints int) bool {
	if !e.exposesLate || hints > 1 {
		return false
	}
	k := (e.target - s.me + s.n) % s.n
	for j := 1; j < k-1; j++ {
		if !s.willPlay((s.me + j) % s.n) {
			return false // 他可能棄牌換回提示，讓後面的人去救
		}
	}
	return true
}

// nextHasRealClue：next 有確實能給的提示（剩 hints 個提示時）：我看得到的其他玩家（不含我——他會不會提示我，
// 要看我看不到的牌，All 4's Test——也不含 next）有沒被提示、現在就能打、不違反 Good Touch 的牌，或 chop 上有必須保留的牌；
// next 自己手上已提示、可能是同一張的牌除外（Level 12 Duplication Responsibility：他不會冒重複的風險）。used 是已經被提示掉的牌。
func (s *state) nextHasRealClue(next, hints int, used []int) bool {
	if hints <= 0 {
		return false
	}
	mayDup := func(t ident) bool {
		return slices.ContainsFunc(s.hands[next], func(id int) bool { return s.gotten(id) && s.notes[id].poss.has(t) })
	}
	for p := range s.n {
		if p == s.me || p == next {
			continue
		}
		for _, id := range s.hands[p] {
			if slices.Contains(used, id) {
				continue
			}
			if t := identOfCard(s.cards[id]); !s.gotten(id) && s.playableNow(t) && !mayDup(t) &&
				!s.gottenAs(s.me, s.me, t, id) && s.cleanClueFor(p, id) {
				return true
			}
		}
		if ch := s.chop(p); ch >= 0 && !slices.Contains(used, ch) && s.needsSave(p, ch) && !mayDup(identOfCard(s.cards[ch])) {
			return true
		}
	}
	return false
}

// tempoCMNextPlays：e 是讓下一位下一手就打牌的 Tempo Clue Chop Move（焦點他確定現在能打），可以當成 play clue 比較。
func (s *state) tempoCMNextPlays(e clueEval) bool {
	return e.kind == kindChopMove && e.cmKind == cmTempo && e.nextPlays && e.understood && !e.misleads && e.cmWaste == 0
}
