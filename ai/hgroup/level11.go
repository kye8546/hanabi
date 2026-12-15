// Level 11（docs/level-11.mdx）：Bluffs。
//
// Bluff 只能從 Bluff Seat 給（給提示者的下一位盲打），而且他必須在下一手就盲打（Lie Principle）：所以 Bluff 一定在
// 提示之後的第一個行動兌現，在那之前沒有別人行動。提示當下大家照原本的方式解讀（Bob's Truth Principle：被 Bluff 的人
// 看不到自己的牌，只會以為是 finesse 自己；看得到別人有連接牌就當成 finesse 他），等他盲打出牌後再照 Cathy's Connecting
// Principle 判斷：接得上提示就是 finesse，接不上（或接得上但不可能是 finesse）而焦點可能是差一張就能打的牌，就是 Bluff
// （detectBluff），焦點記成那些牌，他不再往下盲打（Bluff 優先於 Layered Finesse）。

package hgroup

import (
	"slices"

	"hanabi/game"
)

// bluffSeat：giver 坐在 p 的 Bluff Seat（p 是他的下一位）。
func (s *state) bluffSeat(giver, p int) bool { return (giver+1)%s.n == p }

// bluffSeatFirst（Level 11 Mistaking a Layered Finesse for a Bluff、Clue Interpretation & Occam's Razor）：obs 坐在給提示者的
// Bluff Seat（不是接收者），看得到焦點 t 是合法的 Bluff 目標（差一張就能打；Level 13 起也包括差兩張的 3）。這時他是
// reacting player：他不盲打，這個提示就不可能是 Bluff。原文「Bluffs take precedence over Layered Finesses from Bluff Seat」、
// Occam's Razor 選盲打最少的讀法。照一般的找法（看得到的優先）算出的計畫是「別人先盲打 layer、再盲打連接牌」，而他自己
// 也還要盲打後面的連接牌時，finesse 他自己（或 Bluff 他）的盲打比較少、他反正都被 finesse 了：別人 finesse position 後面
// 藏著的連接牌不優先於他自己看不到的 finesse position（connect）。他自己不在那個計畫裡時照舊等（使用者回報 20261124-171446、
// 20261113-172152 的 Layered Reverse Finesse：Bluff Seat 的人看得出是別人的 Layered Finesse，不盲打）。
// 使用者回報 20261215-113950 t2：使用者第一回合用「3」點 AI-3 的 B3（3 Bluff），AI-1 看到 AI-2 的 W1 後面是 B1，
// 以為是 Layered Finesse AI-2、自己再打 B2，就不盲打，改給紅色；原文 Known Bluff 的例子正是「沒有牌打出時『3』點到的牌」。
func (s *state) bluffSeatFirst(obs, giver, R int, t ident) bool {
	if !s.knows(lvBluff) || obs == R || !s.bluffSeat(giver, obs) {
		return false
	}
	missing := t.rank() - s.stacks[t.color()] - 1
	return missing == 1 || missing == 2 && t.rank() == 3 && s.knows(lv3Bluff)
}

// bluffSlot：提示後 B 被 finesse / Bluff 時會盲打的牌：最左邊沒被提示、沒被 Chop Move、不是這次點到的牌。
// 他手上有別的提示要盲打、還沒打的牌時回傳 -1——Queued Bluffs 不合法：他會先打那張，Bluff 不會在下一手兌現。
// rec 是這次提示（被它 finesse 的牌不算別的提示的；給提示前模擬時是 nil）。
func (s *state) bluffSlot(rec *clueRec, B int, touched []int) int {
	fp := -1
	for _, id := range s.hands[B] {
		n := s.notes[id]
		if n.finessed && !n.clued && (rec == nil || n.finRec != rec) {
			return -1
		}
		if fp < 0 && !n.clued && !n.cm && !slices.Contains(touched, id) {
			fp = id
		}
	}
	return fp
}

// bluffBlocked：B 從 finesse position 盲打出 x（played）不能當成 rec 的 Bluff——他多半是在接別的提示：
// 別的提示要他盲打這張，或他從較早的某個提示之後還沒輪過、x 可能是那個提示的焦點的連接牌（從我的角度那個提示
// 也許不需要他——例如我以為自己的已提示牌就是連接牌——但他看得到我的牌）。自我對局 4 人局 seed 159：綠色要 AI-1 盲打 g1，
// AI-3 以為自己被「1」點到的牌可能是 g1；AI-0 接著用「3」點 AI-1，AI-1 盲打出 g1，被讀成「3」的 Bluff。
// rec 是 nil 時是給提示前的模擬（所有已記錄的提示都比它早）。
func (s *state) bluffBlocked(rec *clueRec, B, played int, x ident) bool {
	for _, r := range s.recs {
		if r == rec {
			continue
		}
		// 接收者自己的 Self-Finesse 沒有 layer（盲打出什麼焦點就要對上它）：盲打出的不是那張，就不是在接它
		uses := func(d dep) bool { return d.card == played && (d.player != r.target || d.id == x) }
		usesAll := func(cs []cand) bool {
			return len(cs) > 0 && !slices.ContainsFunc(cs, func(c cand) bool { return !slices.ContainsFunc(c.deps, uses) })
		}
		// 計畫要他盲打這張，或那個提示的每種解讀都要他盲打這張（只有部分解讀要時，看得到焦點的他多半知道不是）。
		// 我、他和這次的給提示者都看得到那個提示的焦點時，那些解讀只是看不到焦點的接收者的猜測，照實際牌面的計畫判斷就好
		// （使用者回報 20261112-142830：「3」點 AI-3 的 Y3，AI-3 以為可能是 R3、要 AI-1 盲打 R2；使用者接著用藍色 Bluff AI-1，
		// AI-1 盲打出 R2，以前因為 AI-3 的解讀都要那張 R2 而不當成 Bluff，以為是 Layered Finesse、再把下一張當 B2 盲打錯）。
		// 給提示前的模擬（rec 是 nil）照舊保守：看不到焦點的接收者會讀錯
		if _, seen := s.see(s.me, r.focus); seen && rec != nil && rec.giver != r.target && B != r.target {
			if slices.ContainsFunc(r.plan, uses) {
				return true
			}
			continue
		}
		if slices.ContainsFunc(r.plan, uses) || usesAll(r.cands) || len(r.cands) == 0 && usesAll(r.fallback) {
			return true
		}
	}
	for _, r := range s.recs {
		if r == rec || r.seq <= s.acted[B] || s.holder(r.focus) < 0 {
			continue
		}
		// fallback（接收者自己的 self-finesse 等）只在所有 cands 都失敗後才升格，save 解讀不會失敗，所以只看 cands
		// （使用者回報 20261112-165325 t8：AI-2 的「5」是給 AI-1 的 5 Stall，fallback 留著「R5，self-finesse R1–R4」，
		// 使用者接著用白色 Bluff AI-1，AI-1 盲打出 R1，以前因此不當成 Bluff，一直把 AI-2 的 W3 記成「W2 或 W3」，
		// t41 誤以為要 Double Finesse 自己而 Certain Discard）
		if len(r.cands) > 0 && !slices.ContainsFunc(r.cands, func(c cand) bool { return !c.save }) {
			// 那個提示只可能是 save clue：save clue 不會讓人盲打，他不是在接它（使用者回報 20261111-150307：AI-2 的「2」救下
			// AI-1 chop 上的 2，使用者接著用綠色 Bluff AI-1，AI-1 盲打出 Y1，以前以為可能是在接自己被救下的 Y2 而不當成 Bluff，
			// 又盲打下一張當 G1 而打錯）
			continue
		}
		// 用得到他的牌的解讀，若是因為這次的給提示者「沒盲打」才補上的（retryFinesse：他那一手就是這個提示），不算——
		// 這個提示讓下一位盲打，是原文 Urgency Principle 的第一個例外（「giving a clue that causes a Finesse」），他只是延後，
		// 不是讓出（使用者回報 20261124-101437 之後，不重要的 chop 提示不再算延後；20261117-102820 t29 使用者的藍色
		// 點到 AI-2 chop 上的 B4，AI-3 就把紅色補成「Ambiguous Finesse，AI-1 有 R2」，AI-1 盲打出 R2 又被當成接紅色）
		passedNow := false
		for i, p := range r.passed {
			if rec != nil && p == rec.giver && r.passSeq[i] == rec.seq {
				passedNow = true
			}
		}
		// 但只有那個提示有「完全用不到 x、焦點也不是 x」的解讀時才可能是延後：其他解讀不是焦點就是 x（給提示者看得到它，
		// 不會 Bluff 出重複的 x），就是要有人打出 x（他看得到 B 的 finesse position 是 x，會認為 B 已被 finesse，
		// Queued Bluff 不合法）——B 盲打出的 x 一定是在接那個提示（使用者回報 20261130-112150 t4：使用者藍色點 AI-1 的 B2，
		// AI-2、AI-3 的 finesse position 都是 B1，AI-2 讓給 AI-3、改用綠色點 AI-1 的 G1，AI-3 盲打出 B1，
		// AI-1 讀成綠色的 Bluff（G2 / G3），一直不打 G1）
		if passedNow && !slices.ContainsFunc(append(slices.Clone(r.cands), r.fallback...), func(c cand) bool {
			return c.id != x && !slices.ContainsFunc(c.deps, func(d dep) bool { return d.id == x })
		}) {
			passedNow = false
		}
		if r.target == s.me && B != s.me && rec != nil && (passedNow || !slices.ContainsFunc(append(slices.Clone(r.cands), r.fallback...), func(c cand) bool {
			return slices.ContainsFunc(c.deps, func(d dep) bool { return d.player == B })
		})) {
			// 我是那個提示的接收者、看不到焦點，但他看得到：他只會照實際的計畫接它。我替那個提示算的解讀（含 fallback）
			// 都用不到他的牌時，就沒有一種說得通的計畫要他盲打——他不是在接它（使用者回報 20261117-102820 t30：
			// AI-2 的紅色點 AI-3 的 M1，AI-3 的解讀是 M1 或「R4，Reverse Finesse 使用者的 R2」；使用者接著用藍色
			// Bluff AI-1，AI-1 盲打出 R2，AI-3 以前以為可能是在接紅色而不當成 Bluff，照「Reverse Finesse 自己的 B3」盲打錯 W5）
			continue
		}
		ids := s.notes[r.focus].poss
		if t, ok := s.see(s.me, r.focus); ok && rec != nil {
			ids = setOf(t) // 給提示前模擬時保守一點：看不到焦點的人（例如它的持有者）只知道共同筆記
		}
		if slices.ContainsFunc(ids.list(), func(t ident) bool { return t.color() == x.color() && t.rank() > x.rank() }) {
			return true
		}
	}
	return false
}

// bluffConnects（Cathy's Connecting Principle）：盲打出的 x 和提示 h「接得上」——顏色提示點得到 x（彩虹牌接得上任何顏色，
// 原文 Example 7），數字提示 x 正好小一號（Example 3：3 接得上 4；Example 4：1 接不上 4，就算可能是 Triple Finesse）。
// 只照原文：中間隔著已提示的牌（例如「4」、別人已提示的 b3、盲打出 b2）也算接不上——那是 Bluff Through Already-Clued
// Cards，bluffTargets 照樣找得到 b4；「中間的牌 prompt 得到」要看各人看不到的手牌，判斷會不一致
// （自我對局 4 人局 seed 42：「5」點 W5、盲打出 W3，給提示者以為自己可能有已提示的 W4，讀成 finesse 而盲打錯）。
func (s *state) bluffConnects(rec *clueRec, x ident) bool {
	h := rec.hint
	if h.Kind == game.HintColor {
		return hintSet(h).has(x)
	}
	return x.rank()+1 == h.Rank
}

// bluffFinesse：焦點可能是 x 那一色、比 x 大的牌（x 可以是它的連接牌，finesse 說得通）。只看提示資訊與接收者看得到的牌——
// 旁觀者替接收者算的解讀會把連接牌放在自己看不到的 finesse position 上，不能拿來判斷（原文 Example 6 / 8：
// 接得上，但焦點的負向資訊排除了那一色，就是 Bluff）。
func (s *state) bluffFinesse(rec *clueRec, ex idSet, x ident) bool {
	for _, t := range (ex & s.useful()).list() {
		if t.color() == x.color() && t.rank() > x.rank() && !s.gottenAs(rec.target, rec.giver, t, rec.focus) && s.remainingFor(rec.target, t) > 0 {
			return true
		}
	}
	return false
}

// bluffTargets：Bluff 的盲打 x 打出後，從接收者 R 的角度，焦點可能是哪些差一張就能打的牌（Bluff 的目標）：
// 下一張該打的牌沒有人有（沒被拿到、也 prompt 不到——那張就是 Bluff 少的那一張），中間其他的牌都已被拿到或 prompt 得到
// （Bluffs Through Already-Clued Cards）。差兩張以上的牌不能當 Bluff 的目標（原文：「Bluffs on two-away-from-playable cards
// are normally illegal」）。ex 是焦點的提示資訊；assigns[t] 是焦點是 t 時中間被 prompt 到的已提示牌（它們就是那幾張）。
func (s *state) bluffTargets(rec *clueRec, ex idSet, played int, x ident) (idSet, map[ident][]dep) {
	defer s.saveSim()()
	s.sameClue, s.free, s.clueSeq = rec.fresh, rec.free, rec.seq
	s.skipCards = append(slices.Clone(s.skipCards), played)
	// 「差一張就能打」照盲打之前的煙火判斷：原文 Level 13 The 3 Bluff 開頭說 Bluff 點到的牌是差一張就能打的，
	// 它的 Example 5（「3」點到 r3、Bob 盲打出 r1）是 Level 13 另外約定的 3 Bluff——提示當下差兩張、只因為盲打出
	// 同色的牌才變成差一張的，不是 Level 11 的 Bluff 目標（使用者回報 20261106-123034 t15：AI-2 用「3」點使用者 chop 上
	// 的 Y3、要他盲打出 Y1，那時 Y3 還差 Y1、Y2 兩張）
	saved := s.stacks
	defer func() { s.stacks = saved }()
	s.stacks[x.color()] = x.rank() - 1

	R, giver := rec.target, rec.giver
	var targets idSet
	assigns := map[ident][]dep{}
	for _, t := range (ex & s.useful()).list() {
		if s.playableNow(t) || s.gottenAs(R, giver, t, rec.focus) || s.remainingFor(R, t) <= 0 {
			continue
		}
		// 和盲打出的牌同色：它缺的下一張就是 x 本身，x 經由中間已提示的牌接上了它，是 finesse（照盲打之前的煙火，
		// 它差兩張以上），不是 Bluff 的目標（使用者回報 20261110-101232：「4」點 AI-3 的 G4，AI-1 盲打出 G2、
		// AI-3 被綠色點過的 G3 被 prompt，以前讀成 Bluff）
		if t.color() == x.color() {
			continue
		}
		c := t.color()
		used := append([]int{rec.focus, played}, rec.fresh...)
		var deps []dep
		ok := true
		for r := s.stacks[c] + 1; r < t.rank() && ok; r++ {
			m := identOf(c, r)
			next := r == s.stacks[c]+1
			restore := s.saveSim()
			if next {
				// 下一張該打的牌：B 看得到我的手牌，我手上已提示的牌若是它，他會當成 prompt、不會盲打——他盲打了，
				// 我手上的就不是它（我看不到自己的牌，筆記上的「可能」不算；自我對局 4 人局 seed 13）
				s.skipCards = append(slices.Clone(s.skipCards), s.hands[s.me]...)
				s.notPrompt = append(slices.Clone(s.notPrompt), s.hands[s.me]...)
			}
			got := s.alreadyGotten(R, giver, m, used) >= 0
			var d dep
			var took []int
			prompt := false
			if !got {
				d, took, prompt = s.findPrompt(R, giver, m, used)
			}
			restore()
			switch {
			case next:
				ok = !got && !prompt // 下一張該打的牌就是 Bluff 少的那一張
			case prompt:
				deps = append(deps, d)
				used = append(used, took...)
			case !got:
				ok = false // 還差第二張：不是 Bluff 的目標
			}
		}
		if ok {
			targets |= setOf(t)
			assigns[t] = deps
		}
	}
	return s.extraBluffTargets(rec, ex, x, targets, assigns), assigns
}

// detectBluff（Level 11）：上一個行動是 giver 給的提示 rec，他的下一位（Bluff Seat）接著從 finesse position 盲打出 x。
// 照 Cathy's Connecting Principle：x 接得上提示、也有解讀要它（finesse）就照一般流程；否則焦點可能是差一張就能打的牌時
// 就是 Bluff——焦點記成那些牌，為這個提示寫下的其他連接（例如以為是 Layered Finesse、要他繼續盲打，或旁觀者以為要
// finesse 自己）全部作廢。Self-Bluff 只能用數字提示（顏色的 Self Color Bluff 是更高等級的技巧）。
func (s *state) detectBluff(e game.Event, rec *clueRec) bool {
	if !s.knows(lvBluff) || rec == nil || rec.push || !s.bluffSeat(rec.giver, e.Player) || s.holder(rec.focus) != rec.target ||
		e.Player == rec.target && rec.hint.Kind != game.HintRank {
		return false
	}
	played := e.Card.ID
	if s.bluffSlot(rec, e.Player, nil) != played || s.gdCard(played) {
		return false
	}
	x := identOfCard(e.Card)
	if s.bluffBlocked(rec, e.Player, played, x) {
		return false
	}
	gtb, gtbOld := -1, note{}
	if s.bluffConnects(rec, x) && s.bluffFinesse(rec, s.notes[rec.focus].explicit, x) {
		// Level 13 The Good Touch Bluff：接得上的那張只可能是我手上已提示的那張，給提示者才會這樣給
		id, u := s.goodTouchBluffCard(rec, x)
		if id < 0 {
			return false // 接得上，是 finesse
		}
		gtb, gtbOld = id, *s.notes[id]
		s.notes[id].poss = setOf(u)
		if s.bluffFinesse(rec, s.notes[rec.focus].explicit, x) {
			*s.notes[id] = gtbOld
			return false
		}
	}
	// 先撤掉為這個提示寫下的連接筆記（例如旁觀者以為要 finesse 自己、記成被 finesse 的 r2，或被 prompt 成 r3 的已提示牌），
	// 照沒有這個提示的連接來找目標；不是 Bluff 就還原
	saved := s.undoBluffDeps(rec, played)
	restore := func() {
		for id, n := range saved {
			*s.notes[id] = n
		}
		if gtb >= 0 {
			*s.notes[gtb] = gtbOld
		}
	}
	targets, assigns := s.bluffTargets(rec, s.notes[rec.focus].explicit, played, x)
	if targets == 0 {
		restore()
		return false // 沒有可以當 Bluff 目標的牌（原文 Example 5：那就是 finesse，例如 Layered / Triple Finesse）
	}
	// Bluff 點到的牌一定差一張就能打（原文：「Bluffs on two-away-from-playable cards are normally illegal」；Mistaking a Layered
	// Finesse for a Bluff：「if Alice gives a clue to Bob which is not a legal Bluff target, the clue should always be interpreted
	// as a Layered Finesse」）。看得到焦點、它不在目標裡的人（包括盲打的人自己）照 Layered Finesse 讀，他繼續盲打——
	// 給提示者弄錯了的話他會打錯，那是給提示者的責任。看不到焦點的接收者分不出來：兩種都留著，等他下一個行動
	// （繼續盲打就是 Layered Finesse，沒有就是 Bluff，Lie Principle）；看得到的人替接收者算的解讀（共同筆記）也一樣。
	// 使用者回報 20261118-121252：使用者紅色點 AI-3 的 R3、要 Layered Finesse AI-1 的 W1、R1、R2，大家以前都讀成
	// Bluff（R2），AI-1 打出 W1 就停了。
	truth, see := s.see(s.me, rec.focus)
	if gtb >= 0 && (!see || !targets.has(truth)) {
		restore()
		return false
	}
	if alt := s.layeredAlt(rec, e.Player, played, x, targets); alt || see && !targets.has(truth) {
		restore()
		if alt {
			drop := func(cs []cand) []cand { return slices.DeleteFunc(cs, func(c cand) bool { return targets.has(c.id) }) }
			rec.cands, rec.fallback = drop(rec.cands), drop(rec.fallback)
			rec.bluffAlt, rec.bluffAssigns, rec.bluffBy, rec.bluffX = targets, assigns, e.Player+1, x
		}
		if !see || !targets.has(truth) {
			return false
		}
		// 看得到焦點就是 Bluff 的目標（盲打的人看得到，不會再盲打）：照 Bluff 讀，只有共同筆記暫時保留兩種
		s.undoBluffDeps(rec, played)
		rec.bluffAlt, rec.bluffAssigns, rec.bluffBy = 0, nil, 0
	}
	s.applyBluff(rec, targets, assigns)
	s.bluffDone(rec, played, x)
	return true
}

// undoBluffDeps：撤掉為 rec 寫下的連接筆記（Bluff 的讀法不需要它們），回傳原本的筆記（不是 Bluff 時還原用）。
func (s *state) undoBluffDeps(rec *clueRec, played int) map[int]note {
	saved := map[int]note{}
	all := append([][]dep{rec.plan}, append(depsOf(rec.cands), depsOf(rec.fallback)...)...)
	// 同一張牌被幾種解讀寫成不同的牌面時，筆記是它們的聯集（例如 Hard Bluff 的 Cathy：她的 3 被寫成「r3 或 b3」），也要撤掉
	ids := map[int]idSet{}
	for _, ds := range all {
		for _, d := range ds {
			ids[d.card] |= setOf(d.id)
		}
	}
	for _, ds := range all {
		for _, d := range ds {
			if _, done := saved[d.card]; done || d.card == played || d.card == rec.focus || s.holder(d.card) < 0 || !slices.Contains(rec.changed, d.card) {
				continue
			}
			if n := s.notes[d.card]; n.finRec == rec || !n.finessed && n.poss&^ids[d.card] == 0 {
				saved[d.card] = *n
				s.resetNote(d.card)
			}
		}
	}
	return saved
}

// bluffDone：rec 確定是 Bluff 之後，盲打出的牌（played，可能已不在手上）不算被這個提示拿到，給提示者看得到的已提示牌都不是 x。
// 盲打出的牌不算被拿到：只有給提示者和他自己（還有以為是 finesse 他的人）記過它被 finesse，
// 照它做 Good Touch 排除（revealGTP）會讓各家筆記不一致（自我對局 5 人局 seed 201：Bluff 盲打出 w1 後，
// 只有其中兩人把別人被「1」點到的牌排除了 w1，出牌順序與 Order Chop Move 的判斷就不同）
func (s *state) bluffDone(rec *clueRec, played int, x ident) {
	if n, ok := s.note(played); ok && !n.clued {
		n.finessed, n.finRec, n.giver = false, nil, -1
	}
	s.bluffDenies(rec.giver, played, x)
}

// layeredAlt：B 從 finesse position 盲打出 x 之後，從看不到焦點的我的角度，rec 還可能是 Layered Finesse——有不是 Bluff 目標的
// 解讀要 B 盲打這張（x 是 layer，他還要接著盲打）。接收者自己的 Self-Finesse 沒有 layer，不算。
func (s *state) layeredAlt(rec *clueRec, B, played int, x ident, targets idSet) bool {
	if B == rec.target {
		return false
	}
	return slices.ContainsFunc(rec.cands, func(c cand) bool {
		return !targets.has(c.id) && slices.ContainsFunc(c.deps, func(d dep) bool {
			return d.player == B && d.finesse && d.card == played && d.id != x
		})
	})
}

// resolveBluffAlt：Bluff 與 Layered Finesse 分不出來的提示（rec.bluffAlt），盲打的人下一個行動揭曉：他接著盲打這個提示要的
// 下一張就是 Layered Finesse（他看得到焦點不是合法的 Bluff 目標），否則是 Bluff（Lie Principle：Bluff 只要他打一張）。
// 在事件處理（checkDeps）之前呼叫。
func (s *state) resolveBluffAlt(e game.Event) {
	if e.Type == game.EvDraw {
		return
	}
	for _, rec := range s.recs {
		if rec.bluffBy == 0 || rec.bluffBy-1 != e.Player {
			continue
		}
		targets, assigns := rec.bluffAlt, rec.bluffAssigns
		rec.bluffAlt, rec.bluffAssigns, rec.bluffBy = 0, nil, 0
		played := -1
		if e.Type == game.EvPlay || e.Type == game.EvMisplay {
			played = e.Card.ID
		}
		// 打出的是之後才被提示點到的牌，不是盲打（被直接提示後照已提示的牌打出）
		if played >= 0 && !(s.notes[played].clued && s.notes[played].cluedAt > rec.seq) && slices.ContainsFunc(rec.cands, func(c cand) bool {
			return slices.ContainsFunc(c.deps, func(d dep) bool { return d.player == e.Player && d.finesse && d.card == played })
		}) {
			// 他繼續盲打：Layered Finesse，焦點不是 Bluff 的目標
			if n, ok := s.note(rec.focus); ok && n.poss&^targets != 0 {
				n.poss &^= targets
			}
			if rec.target == s.me {
				s.markCommon(rec)
			}
			continue
		}
		s.undoBluffDeps(rec, -1)
		s.applyBluff(rec, targets, assigns)
		s.bluffDone(rec, -1, rec.bluffX)
	}
}

// bluffDenies：Bluff 的盲打出 x 之後，給提示者看得到的已被拿到的牌都不是 x——他要負責盲打出的牌不和看得到的已提示牌重複
// （Good Touch；AI 自己給 Bluff 時也要求 x 沒被別處拿到，evalBluff）。這只用大家都知道的事（這是 Bluff、盲打出的是 x、
// 誰看得到哪張），各家照同一個規則排除，不像 revealGTP 要看誰把盲打的牌記成被 finesse。給提示者自己手上的他看不到，不算。
// 使用者回報 20261113-165056：t2 AI-1 用「1」點到 AI-3 的 K1，t5 使用者藍色 Bluff、AI-1 盲打出 R1；使用者看得到 AI-3 的 1，
// 是 R1 的話不會這樣 Bluff，所以那張是 K1。AI-3 以前一直記成「R1 或 K1」而不打。
func (s *state) bluffDenies(giver, played int, x ident) {
	for p, h := range s.hands {
		if p == giver {
			continue
		}
		for _, id := range h {
			n := s.notes[id]
			if id == played || n.giver < 0 || n.bad || !n.poss.has(x) || n.poss.count() == 1 {
				continue
			}
			n.poss &^= setOf(x)
		}
	}
}

// applyBluff：rec 確定是 Bluff（連接筆記已撤掉）。焦點記成 Bluff 的目標；中間被 prompt 到的已提示牌，
// 目標只剩一種（或我看得到焦點）時記成那幾張（Bluffs Through Already-Clued Cards：Cathy 的 3 就是 r3）。
func (s *state) applyBluff(rec *clueRec, targets idSet, assigns map[ident][]dep) {
	rec.plan, rec.fallback, rec.cands, rec.bluff = nil, nil, nil, true
	for _, t := range targets.list() {
		rec.cands = append(rec.cands, cand{id: t})
	}
	n := s.notes[rec.focus]
	defer func() { s.refreshSideCards(rec, targets) }()
	n.willPlay = true
	truth, see := s.see(s.me, rec.focus)
	if see && !targets.has(truth) {
		// 我看得到的實際牌面不在推得的目標中（不是合法的 Bluff，但盲打的人沒有繼續盲打——resolveBluffAlt）。
		// Bluff 的讀法只看大家都知道的資訊，接收者一定照它記，
		// 所以照樣寫進共同筆記，Fix Clue 才看得出他記錯、會打錯（使用者回報 20261106-151527：t16 使用者紅色點 AI-2 的 R4，
		// AI-1 盲打出 G3，大家讀成 Bluff、R3；AI-1 看得到是 R4 就不寫，一直不知道 AI-2 以為是 R3，t29 還提示使用者的 R2，
		// t33 AI-2 打錯 R4）。中間的牌（assigns）不寫：那是照錯的目標推的
		if p := n.explicit & targets; p != 0 {
			n.poss = p
		}
		return
	}
	t, ok := targets.single()
	if see {
		t, ok = truth, true
	}
	if ok {
		for _, d := range assigns[t] {
			s.markDep(rec, d)
		}
		// 記下中間的牌之後，別處已被拿到的牌面就不是焦點（Cathy 推得自己的 3 是 r3 後，Donald 的紅牌就不是 r3）
		for _, u := range targets.list() {
			if u != t && s.gottenAs(rec.target, rec.giver, u, rec.focus) {
				targets &^= setOf(u)
			}
		}
	}
	if p := n.explicit & targets; p != 0 {
		n.poss = p
	}
}

// refreshSideCards：焦點的讀法改成 Bluff（目標 targets）後，這個提示一起點到的新牌補回 Bluff 目標裡的牌面——
// 提示當下焦點看起來確定是某張（例如接已提示牌的 delayed play clue），Good Touch「不會和焦點重複」排除了它；
// 改成 Bluff 後焦點不確定，那個牌面就可能是一起點到的牌（焦點確定時照舊排除；只補回提示資訊容許、還有用、
// 別處沒被拿到的牌面，其他推論不動）。
// 使用者回報 20261211-164353：t7 AI-2 用「3」點 AI-1 chop 上的 B3 與 slot 2 的 Y3，AI-1 起初讀成接 AI-3 已提示 Y2 的 Y3，
// slot 2 就排除了 Y3；t8 AI-3 盲打出 B1、改讀成 Bluff 後仍記成 G3 / B3，B3 打出後是 G3，t28 G3 打出後當成垃圾在 t30 棄掉。
func (s *state) refreshSideCards(rec *clueRec, targets idSet) {
	if f, ok := s.notes[rec.focus].poss.single(); ok {
		targets &^= setOf(f)
	}
	for _, id := range rec.fresh {
		n := s.notes[id]
		if id == rec.focus || !s.live(id) || n.cm {
			continue
		}
		for _, i := range (n.explicit & targets & s.freshUseful(rec.target, rec.giver, id)).list() {
			if !s.trash(i) {
				n.poss |= setOf(i)
			}
		}
	}
}

// guided（Level 11 Guide Principle）：上一位剛給的提示要我盲打（我坐在他的 Bluff Seat；finesse 或 Bluff 都一樣）。
// 他在引導我現在就盲打，不必先替下一位救 chop——他需要我救的話會晚點再給（Lie Principle：Bluff 不在下一手兌現就不成立）。
func (s *state) guided() bool {
	rec := s.lastClue
	return s.knows(lvBluff) && rec != nil && s.bluffSeat(rec.giver, s.me) && slices.ContainsFunc(s.hands[s.me], func(id int) bool {
		n := s.notes[id]
		return n.finessed && !n.clued && n.finRec == rec
	})
}

// bluffRead（Level 11，給提示前模擬）：照計畫 plan，我的下一位 B 下一手就會從 finesse position 盲打出 x（finesse 或 Layered
// Finesse 的 layer）；大家照 Cathy's Connecting Principle 會不會把它讀成 Bluff（焦點是差一張就能打的牌）。
// 回傳讀成 Bluff 時焦點的目標、中間被 prompt 的牌，以及 B 盲打的那張牌。
func (s *state) bluffRead(R int, h game.Hint, it interp, touched []int, plan []dep) (idSet, map[ident][]dep, int, bool) {
	B := (s.me + 1) % s.n
	i := slices.IndexFunc(plan, func(d dep) bool { return d.player == B })
	if i < 0 || !plan[i].finesse || !s.playableNow(plan[i].id) || B == R && h.Kind != game.HintRank {
		return 0, nil, -1, false
	}
	fp := plan[i].card
	if s.bluffSlot(nil, B, touched) != fp {
		return 0, nil, -1, false
	}
	c, ok := s.card(fp)
	if !ok || !s.playableNow(identOfCard(c)) {
		return 0, nil, -1, false
	}
	x := identOfCard(c)
	defer s.saveSim()()
	s.pending, s.pendingGiver, s.touchedNow = touched, s.me, touched
	s.overlay = map[int]idSet{}
	for id, ex := range it.explicit {
		s.overlay[id] = s.notes[id].poss & ex
	}
	rec := &clueRec{giver: s.me, target: R, focus: it.focus, fresh: it.newCards, free: it.free, seq: s.seq, hint: h}
	ex := it.explicit[it.focus]
	if s.bluffConnects(rec, x) && s.bluffFinesse(rec, ex, x) {
		return 0, nil, -1, false
	}
	targets, assigns := s.bluffTargets(rec, ex, fp, x)
	return targets, assigns, fp, targets != 0
}

// evalBluff（Level 11，給提示）：實際焦點 t 照一般解讀接不上（沒有計畫），但我的下一位 B（我坐在他的 Bluff Seat）的
// finesse position 是現在就能打的 x：給這個提示，B 照 Bob's Truth Principle 以為是 finesse 自己而盲打出 x，大家照 Cathy's
// Connecting Principle 讀成 Bluff，焦點記成差一張就能打的牌——t 要在其中。B 是接收者時是 Self-Bluff，只能用數字提示。
// 價值：x 打出（一張），焦點 t 也被拿到；中間被 prompt 的已提示牌（Bluffs Through Already-Clued Cards）多知道是哪張。
func (s *state) evalBluff(R int, h game.Hint, it interp, touched []int, ev clueEval, dist int) (clueEval, bool) {
	B := (s.me + 1) % s.n
	if !s.knows(lvBluff) || !it.hasTruth || it.planOK || it.tempo || it.anySave || it.distribution || ev.bad > 0 ||
		B == R && h.Kind != game.HintRank || slices.ContainsFunc(it.cands, func(c cand) bool { return c.save }) {
		return ev, false
	}
	fp := s.bluffSlot(nil, B, touched)
	if fp < 0 {
		return ev, false
	}
	c, ok := s.card(fp)
	if !ok {
		return ev, false
	}
	x := identOfCard(c)
	if !s.playableNow(x) || s.gottenAs(s.me, s.me, x, fp) || s.maybeMine(x) || s.awaited(x, fp) || s.pendingLayer(x, fp) ||
		s.plannedPlay(fp) || s.bluffBlocked(nil, B, fp, x) || !s.bluffeeBlindPlays(B, R, it, touched, fp) {
		return ev, false
	}
	// 之前某個還沒結束的提示有解讀要 B 盲打（例如我是那個提示的接收者，看不到焦點，不知道是不是 Layered Finesse 他）：
	// 他可能先打那張，Queued Bluff 不合法（自我對局 4 人局 seed 238：Alice 綠色 Layered Finesse Cathy 的 b1 → g1，
	// 接收者 Bob 以為是直接的 g1，接著用紅色 Bluff Cathy，看得到焦點的人都以為 Cathy 打出 b1 是在接綠色）
	for _, r := range s.recs {
		if s.holder(r.focus) < 0 {
			continue
		}
		onB := func(d dep) bool { return d.player == B && d.finesse }
		if slices.ContainsFunc(r.plan, onB) || slices.ContainsFunc(depsOf(append(slices.Clone(r.cands), r.fallback...)), func(ds []dep) bool {
			return slices.ContainsFunc(ds, onB)
		}) {
			return ev, false
		}
	}
	// 這個提示用掉最後一個提示、B 的下一位又鎖手時，B 會先棄牌換提示給他（Anxiety Play），不盲打
	if C := (B + 1) % s.n; s.hints <= 1 && C != s.me {
		var tc []int
		if C == R {
			tc = append(slices.Clone(touched), it.cm...)
		}
		if s.publicChop(C, tc) < 0 {
			return ev, false
		}
	}
	// 這個提示自己點到焦點那一色、比它小的牌（例如白色同時點到 w1 與 chop 上的 w2）：Bluff 之後焦點記成差一張就能打，
	// 一起點到的那張只知道是有用的白牌，反而打不出去（自我對局 5 人局 seed 196）
	for _, id := range touched {
		if c := identOfCard(s.cards[id]); id != it.focus && c.color() == it.truth.color() && c.rank() < it.truth.rank() {
			return ev, false
		}
	}
	bd := dep{player: B, card: fp, id: x, finesse: true}
	targets, assigns, _, ok := s.bluffRead(R, h, it, touched, []dep{bd})
	t := it.truth
	if !ok || !targets.has(t) {
		return ev, false
	}
	// 中間的牌：被 prompt 的已提示牌要真的是那張（我手上的看不到，不用）；缺的那張和中間的牌都不能可能在我手上
	// （接收者看得到我的牌，會以為它已被拿到或是連接牌，算出別的目標；Certain Discard 也可能把 Bluff 傳回給我）
	for _, d := range assigns[t] {
		if c, ok := s.card(d.card); d.player == s.me || !ok || identOfCard(c) != d.id {
			return ev, false
		}
	}
	for r := max(s.stacks[t.color()], rankIf(x.color() == t.color(), x.rank())) + 1; r < t.rank(); r++ {
		if s.maybeMine(identOf(t.color(), r)) {
			return ev, false
		}
	}
	ev.kind, ev.understood, ev.misleads, ev.danger, ev.costly = kindPlay, true, false, false, false
	ev.gets, ev.plays, ev.plan, ev.nextPlays, ev.bluff = 1, 1, []dep{bd}, true, true
	ev.score = scorePerPlay + scoreNewGood*(1+ev.newGood+len(assigns[t])) + scoreTrashMarked*ev.trashMarked - scoreFinesseClarity
	if it.chopFocus && s.needsSave(R, it.focus) {
		ev.score += scoreChopSaved
	}
	if h.Kind == game.HintColor {
		ev.score += scoreColor
	}
	ev.score -= dist
	return ev, true
}

// rankIf：cond 成立時是 r，否則 0。
func rankIf(cond bool, r game.Rank) game.Rank {
	if cond {
		return r
	}
	return 0
}

// bluffeeBlindPlays（Bob's Truth Principle）：提示後 B 下一手會從 finesse position（fp）盲打。B 不是接收者時，他看得到焦點，
// 從他的角度唯一的連接就是 finesse 自己（看得到別人有連接牌、或可能是自己的已提示牌就不會盲打——Prompt Bluff 不合法）；
// B 是接收者（Self-Bluff）時，他的每種解讀都要先盲打 fp。他以為 fp 是的牌面都要現在就能打（還不能打時他會先等），
// 而且照他自己看得到的牌推不掉（holderView：他看得到別人手上所有剩下的那張時，就知道不是自己；我手上的牌我看不到，
// 這部分只能冒險）。他手上已被拿到、可能是焦點那一色中間某張的牌（照共同筆記或實際牌面）也不行：他私下可能推得出
// 就是那張而當成 prompt（自我對局 4 人局 seed 175：Bob 已提示的 W3 只有他自己確定，W4 的 Bluff 被他讀成 delayed play clue）。
func (s *state) bluffeeBlindPlays(B, R int, it interp, touched []int, fp int) bool {
	var firsts []dep
	if B == R {
		all := append(slices.Clone(it.cands), it.fallback...)
		if len(all) == 0 || it.selfRisk {
			return false
		}
		for _, c := range all {
			if len(c.deps) == 0 {
				return false
			}
			firsts = append(firsts, c.deps[0])
		}
	} else {
		restore := s.saveSim()
		s.pending, s.pendingGiver, s.touchedNow = touched, s.me, touched
		s.overlay = map[int]idSet{}
		for id, ex := range it.explicit {
			s.overlay[id] = s.notes[id].poss & ex
		}
		ds, ok := s.connect(B, s.me, R, it.focus, it.truth)
		restore()
		// 還要別人（例如接收者自己）也盲打時，他不一定先動（自我對局 3 人局 seed 406）；後面的 finesse 也是他自己時
		// （例如 3 Bluff：他以為是 Double Finesse 自己的 r1、r2）他照樣先盲打第一張
		if !ok || len(ds) == 0 || slices.ContainsFunc(ds[1:], func(d dep) bool { return d.finesse && d.player != B }) {
			return false
		}
		firsts = ds[:1]
	}
	mine := s.certainMine()
	hv := s.holderView(fp, mine)
	for _, d := range firsts {
		if d.player != B || !d.finesse || d.card != fp || !s.playableNow(d.id) || !hv.has(d.id) || s.allMaybeMine(B, d.id) {
			return false
		}
	}
	t := it.truth
	for _, id := range s.hands[B] {
		if !s.gotten(id) || id == fp {
			continue
		}
		u := s.holderView(id, mine)
		if c, ok := s.card(id); ok {
			u |= setOf(identOfCard(c))
		}
		for _, v := range u.list() {
			if v.color() == t.color() && v.rank() < t.rank() && !s.trash(v) {
				return false
			}
		}
	}
	return true
}

// allMaybeMine：B 看得到的牌之外，m 剩下的幾張很可能全在我手上（我看不到自己的牌）。那樣 B 看得到每一張 m，
// 知道自己沒有，就不會以為被 finesse（自我對局 3 人局 seed 301：Bluff 要 Bob 以為自己有 r2，另一張 r2 在 Alice 手上）。
// 剩下的 m 在 B 手上（他看不到）就沒事；否則它們在我手上或牌堆裡，照張數估全在我手上的機率，超過 10% 就不冒險。
func (s *state) allMaybeMine(B int, m ident) bool {
	left := m.copies() - s.discarded[m]
	for p, h := range s.hands {
		if p == s.me {
			continue
		}
		for _, id := range h {
			if c, ok := s.card(id); ok && identOfCard(c) == m {
				if p == B {
					return false
				}
				left--
			}
		}
	}
	mine := 0
	for _, id := range s.hands[s.me] {
		if s.myPoss(id).has(m) {
			mine++
		}
	}
	if left <= 0 {
		return true
	}
	if left > mine {
		return false
	}
	pr := 1.0
	for i := range left {
		pr *= float64(mine-i) / float64(mine+s.deck-i)
	}
	return pr > 0.1
}
