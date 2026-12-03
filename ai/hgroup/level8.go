// Level 8（docs/level-8.mdx）：終局（End-Game）——No Chop Moves in the End-Game（endGame）；
// 被迫的終局拖延（使用者要求所有等級都有）：pace、mustBurn、burnClue。

package hgroup

import (
	"slices"
	"strings"

	"hanabi/game"
)

// endGame（Level 8 The End-Game）：pace 小於人數就是終局（牌堆空了也算），大家都算得出（publicPace）。
// 終局不 Chop Move（No Chop Moves in the End-Game：沒有「之後」可言，不必替之後保留牌）：像 Chop Move 的提示
// 改當成下一個最簡單的解讀，通常是拖延提示（findChopMove、tempoChopMove）；Order Chop Move 與
// Scream / Shout Discard Chop Move 也不算（hanabi-bot 同樣在終局關掉 Last Resorts 的棄牌；挑戰題 3 Cards Left：
// 提示 0 個、Alice 有已知能打的 r4 卻棄牌，是為了換提示讓 Bob 的三張 5 來得及打，不是 Scream Discard）。
func (s *state) endGame() bool {
	return s.knows(lvEndGame) && (s.deck == 0 || s.publicPace() < s.n)
}

// pace = 目前分數 + 牌堆張數 + 人數 − 這局還拿得到的最高分（H-Group Level 8）。
// 每次棄牌 pace 減 1；pace < 0 就不可能拿到最高分。
func (s *state) pace(v game.PlayerView) int {
	best := 0
	for _, c := range s.colors {
		for r := game.Rank(1); r <= game.MaxRank; r++ {
			if r > s.stacks[c] && s.discarded[identOf(c, r)] >= identOf(c, r).copies() {
				break
			}
			best++
		}
	}
	return v.Score() + v.DeckSize + s.n - best
}

// mustBurn：牌堆還有牌、有提示可用，而且這次棄牌會讓最高分拿不到時，必須拖延：
//   - pace 0：再棄一張就不可能拿到最高分。
//   - pace 1，有隊友手上沒有能打的牌，而我的牌可能能打（Pace +1 Rule：讓他去做最後一次棄牌）。
//   - 牌堆只剩 1 張，而某位隊友手上有 2 張以上還需要打的牌（他只剩一回合打不完）。
//   - 牌堆只剩 1 張，我抽走它後的最後一輪（每人一回合、我最後）照順序打不完還需要的牌（finalRoundShort）。
//   - 終局（pace < 人數）推演起來，我這一手拖延比棄牌打得出更多牌（burnHelps）。
func (s *state) mustBurn(v game.PlayerView) bool {
	if v.DeckSize == 0 || v.Hints == 0 {
		return false
	}
	if v.DeckSize == 1 && s.finalRoundShort() {
		return true
	}
	switch s.pace(v) {
	case 0:
		return true
	case 1:
		if s.teammateIdle() && s.mightPlay() {
			return true
		}
	}
	// 隊友手上還需要打的牌比他剩下的回合多（一回合只能打一張），而我不抽牌能讓他多一回合，就拖延
	// （Level 8：Team Distribution / Burning）。牌堆只剩 1 張時，我一棄牌每人就只剩一回合，
	// 任何握有 2 張以上還需要打的牌的隊友都打不完（之後的人也可能接著拖延），一律拖延。
	for k := 1; k < s.n; k++ {
		left := s.turnsLeft(k, v.DeckSize-1)
		if s.teammateNeed(k) > left && (v.DeckSize == 1 || s.turnsLeft(k, v.DeckSize) > left) {
			return true
		}
	}
	// 一般的情況：還需要的牌要照順序由不同人打，我這一手棄牌（抽牌）讓遊戲早一回合結束，後面的牌就來不及
	return s.pace(v) < s.n && s.burnHelps(v)
}

// burnHelps：照終局推演（rolloutFrom），我這一手拖延比棄牌打得出更多牌。和 finalRoundShort 一樣是上限的模型：
// 還需要的牌，別人手上看得到的由他打，看不到的都當成在我手上，每個人都知道自己的牌；之後大家照推演合作
// （能打就打或拖延）。使用者回報 20261106-114653 t53：只差 B3、B4、B5，B3、B4 在 AI-2 手上、B5 在 AI-1 手上，
// 牌堆 2 張、提示 4 個。AI-1 棄掉已知垃圾，AI-2 打 B3 時抽走最後一張，B4 要到最後一輪他的回合才打得出，B5 就來不及；
// AI-1 拖延、使用者也拖延的話，AI-2 打 B4 時才抽走最後一張，AI-1 在最後一輪打 B5。以前只在牌堆剩 1 張時
// 看整串牌的順序，牌堆 2 張時只看每個隊友自己的牌夠不夠回合打。
func (s *state) burnHelps(v game.PlayerView) bool {
	known := make([][]ident, s.n)
	for _, c := range s.colors {
		for r := s.stacks[c] + 1; r <= game.MaxRank; r++ {
			t := identOf(c, r)
			if s.discarded[t] >= t.copies() {
				break
			}
			holder := s.me
			for p, h := range s.hands {
				if p != s.me && slices.ContainsFunc(h, func(id int) bool { return identOfCard(s.cards[id]) == t }) {
					holder = p
					break
				}
			}
			known[holder] = append(known[holder], t)
		}
	}
	return s.rolloutFrom(known, firstStall, 0, v) > s.rolloutFrom(known, firstDiscard, 0, v)
}

// finalRoundShort：牌堆只剩 1 張時，我棄牌抽走它，接著每人只剩一回合（下一位先、我最後）。還需要打的牌中，
// 別人手上看得到的由他們打，看不到的不是在我手上就是那最後一張——抽完都在我手上，只能在最後一回合打。
// 照這個順序、每人最多打一張，最多打得出幾張（每個人都知道自己的牌，是上限）；打不完全部就表示我這一手棄牌
// 讓最高分拿不到，應該拖延。使用者回報 20261028-164449 t53：只差 W4、W5，W5 在使用者手上、W4 只可能在 AI-1
// 手上或牌堆，AI-1 棄掉已知垃圾抽走最後一張，W4 只能在使用者之後打，W5 就來不及。
func (s *state) finalRoundShort() bool {
	order := make([]int, 0, s.n)
	for k := 1; k <= s.n; k++ {
		order = append(order, (s.me+k)%s.n)
	}
	hold := make([]idSet, s.n)
	var need idSet
	for _, c := range s.colors {
		for r := s.stacks[c] + 1; r <= game.MaxRank; r++ {
			t := identOf(c, r)
			if s.discarded[t] >= t.copies() {
				break
			}
			need |= setOf(t)
			seen := false
			for p, h := range s.hands {
				if p != s.me && slices.ContainsFunc(h, func(id int) bool { return identOfCard(s.cards[id]) == t }) {
					hold[p] |= setOf(t)
					seen = true
				}
			}
			if !seen {
				hold[s.me] |= setOf(t)
			}
		}
	}
	stacks := s.stacks
	var best func(i int) int
	best = func(i int) int {
		if i == len(order) {
			return 0
		}
		most := best(i + 1)
		for _, t := range hold[order[i]].list() {
			if stacks[t.color()]+1 == t.rank() {
				stacks[t.color()]++
				most = max(most, 1+best(i+1))
				stacks[t.color()]--
			}
		}
		return most
	}
	return best(0) < need.count()
}

// teammateNeed：我後面第 k 位手上還需要打的牌（我看得到的牌面，不重複計算）有幾種。
func (s *state) teammateNeed(k int) int {
	var need idSet
	for _, id := range s.hands[(s.me+k)%s.n] {
		if t := identOfCard(s.cards[id]); !s.trash(t) {
			need |= setOf(t)
		}
	}
	return need.count()
}

// stepStallBeforePlay（Level 8 End-Game Strategy / Burning）：終局中打牌也會抽牌、讓遊戲提早結束。照原文的問法
// 「Does stalling produce a line that is better than playing?」，把「現在打出確定能打的牌」和「現在拖延（有提示就給
// 拖延提示，提示 0 個就棄牌換一個提示）」各推演到遊戲結束（endgameRollout），拖延能打出的牌比較多才拖延。
// 挑戰題 3 Cards Left：提示 0 個，Alice 打 r4 的話 Bob 的三張 5 來不及打完；棄牌換提示、之後大家拖延才拿得到滿分。
// 試過只看「有隊友的牌比他剩下的回合多」就拖延：大家都替別人拖延、沒人打牌，5 人局 -0.1–0.6。
func (s *state) stepStallBeforePlay(t *turn) (game.Action, string, bool) {
	slot := s.bestPlay()
	if !s.knows(lvEndGame) || t.v.DeckSize == 0 || slot < 0 || !s.endGame() {
		return game.Action{}, "", false
	}
	mine, ok := s.myPoss(s.hands[s.me][slot]).single()
	if !ok {
		return game.Action{}, "", false
	}
	var a game.Action
	var why string
	switch {
	case t.v.Hints > 0:
		ev, ok := s.burnClue(t.clues(s))
		if !ok {
			return game.Action{}, "", false
		}
		a, why = ev.act, "終局拖延：推演起來先拖延、我的牌晚點打，大家打得完的牌比較多"
	case !t.v.CanDiscard():
		return game.Action{}, "", false
	default:
		// 提示 0 個：棄牌換一個提示讓之後的人拖延（要棄得安全：已知垃圾，或我看得到每一張還需要的牌）
		why = "終局：推演起來棄牌換提示讓大家拖延、我的牌晚點打，大家打得完的牌比較多"
		if pa, pwhy, ok := s.positionalMove(t.v); ok && pa.Type == game.ActDiscard {
			a, why = pa, pwhy
		} else if ts := s.trashSlot(false); ts >= 0 {
			a = game.Discard(ts)
		} else if c := s.chop(s.me); c >= 0 && s.seesEvery() {
			a = game.Discard(slices.Index(s.hands[s.me], c))
		} else {
			return game.Action{}, "", false
		}
	}
	if s.endgameRollout(mine, true, t.v) <= s.endgameRollout(mine, false, t.v) {
		return game.Action{}, "", false
	}
	return a, why, true
}

// endgameRollout：從現在推演到遊戲結束，回傳之後最多打得出幾張牌。模型（兩條路線同樣保守）：每個人只打已被拿到、
// 牌面確定（我看得到，或我自己的筆記確定）的牌；沒被提示的牌、之後才給的提示都不算。每一回合，有能打的牌的人
// 可以打（先打能接上別人的那張）或拖延——有提示、牌堆還有牌就給提示（不抽牌），否則棄牌（換回提示）——取打出最多的
// 一條（大家照同一個推演合作）；沒有能打的牌就拖延。牌堆空了之後拖延沒有用，能打就打。
// 我這一手：stall 時拖延，否則打出 mine。局面只由煙火、提示數、牌堆、最後一輪剩幾回合、輪到誰決定，記下算過的。
func (s *state) endgameRollout(mine ident, stall bool, v game.PlayerView) int {
	known := make([][]ident, s.n)
	for p, h := range s.hands {
		for _, id := range h {
			var t ident
			ok := false
			if p == s.me {
				t, ok = s.myPoss(id).single()
			} else {
				t, ok = s.see(s.me, id)
			}
			if ok && s.live(id) && !s.trash(t) {
				known[p] = append(known[p], t)
			}
		}
	}
	first := firstPlay
	if stall {
		first = firstStall
	}
	return s.rolloutFrom(known, first, mine, v)
}

// rolloutFrom 的第一手（我這一手）
const (
	firstPlay    = iota // 打出 mine
	firstStall          // 拖延：有提示、牌堆還有牌就給提示，否則棄牌
	firstDiscard        // 棄牌（抽牌、換回一個提示）
)

// rolloutFrom：endgameRollout 的推演本體。known[p] 是 p 手上推演時會打的牌（還需要的牌面）。
func (s *state) rolloutFrom(known [][]ident, first int, mine ident, v game.PlayerView) int {
	type pos struct {
		stacks                   [game.NumColors]game.Rank
		hints, deck, final, turn int
	}
	memo := map[pos]int{}
	score := func(st [game.NumColors]game.Rank) int {
		n := 0
		for _, c := range s.colors {
			n += int(st[c])
		}
		return n
	}
	var best func(q pos) int
	var actAs func(q pos, t ident, ok, discard bool) int
	// act：q.turn 那位玩家打出 t（ok）或拖延之後，推進到下一回合
	act := func(q pos, t ident, ok bool) int { return actAs(q, t, ok, false) }
	actAs = func(q pos, t ident, ok, discard bool) int {
		before := q.deck
		if ok {
			q.stacks[t.color()] = t.rank()
			if t.rank() == game.MaxRank && q.hints < game.MaxHints {
				q.hints++
			}
			q.deck = max(q.deck-1, 0)
		} else if q.hints > 0 && q.deck > 0 && !discard {
			q.hints--
		} else {
			q.hints = min(q.hints+1, game.MaxHints)
			q.deck = max(q.deck-1, 0)
		}
		switch {
		case q.final > 0:
			q.final--
		case before > 0 && q.deck == 0:
			q.final = s.n
		}
		q.turn = (q.turn + 1) % s.n
		return best(q)
	}
	best = func(q pos) int {
		if q.final == 0 {
			return score(q.stacks)
		}
		if r, ok := memo[q]; ok {
			return r
		}
		p := (s.me + q.turn) % s.n
		var next ident
		found, waiting := false, false
		for _, t := range known[p] {
			if t.rank() <= q.stacks[t.color()] {
				continue
			}
			waiting = true
			if t.rank() != q.stacks[t.color()]+1 {
				continue
			}
			if !found || t.rank() < game.MaxRank && slices.ContainsFunc(known, func(k []ident) bool {
				return slices.Contains(k, identOf(t.color(), t.rank()+1))
			}) {
				next, found = t, true
			}
		}
		for _, k := range known {
			for _, t := range k {
				waiting = waiting || t.rank() > q.stacks[t.color()]
			}
		}
		var r int
		switch {
		case !waiting:
			r = score(q.stacks) // 沒有人有牌要打了
		case !found:
			r = act(q, 0, false)
		case q.deck == 0:
			r = act(q, next, true)
		default:
			r = max(act(q, next, true), act(q, 0, false))
		}
		memo[q] = r
		return r
	}
	start := pos{stacks: s.stacks, hints: v.Hints, deck: v.DeckSize, final: -1}
	return actAs(start, mine, first == firstPlay, first == firstDiscard) - score(s.stacks)
}

// unblocksIdle：我打出 slot 的牌後，某位隊友手上（我看得到）接在它後面的牌就能打，而他現在沒有別張能打——他在等我這張。
func (s *state) unblocksIdle(slot int) bool {
	t, ok := s.myPoss(s.hands[s.me][slot]).single()
	if !ok || t.rank() >= game.MaxRank {
		return false
	}
	nxt := identOf(t.color(), t.rank()+1)
	for q, h := range s.hands {
		if q == s.me {
			continue
		}
		waits, other := false, false
		for _, id := range h {
			c, _ := s.see(s.me, id)
			waits = waits || c == nxt && s.gotten(id)
			other = other || s.playableNow(c) && s.gotten(id)
		}
		if waits && !other {
			return true
		}
	}
	return false
}

// timelyPlays：給 R 的 play clue（焦點是 t，照 plan 打連接牌）之後，遊戲結束前最多真的打得出幾張新牌（連接牌 + 焦點）。
// 這串牌照順序、由各自的持有者在他的回合打出（每人每回合一張）；我給提示之後最多還有
// 牌堆張數 + 剩下的提示（每個提示能拖延一回合不抽牌）+ 人數（最後一輪）個回合，牌堆抽完後就是最後一輪剩下的回合。
// 打不到的牌不算這個提示的價值（常識，所有等級）：使用者回報 20261029-144249 t74，只剩 W3、W4、W5，牌堆 1 張、
// 提示 1 個，W3、W4 都在使用者手上、來不及都打；白色點 AI-2 的 W5（Reverse Finesse 使用者的 W3）被算成打出兩張，
// 勝過直接用「3」提示 W3，其實一樣只打得出 W3，直接的提示不必靠對方讀懂 finesse。
// 中間的牌不在計畫裡、也找不到已被拿到的那張時（例如在我手上不確定的牌），照舊算全部。
// 這次提示點到、持有者本來不知道要打的連接牌，也是這個提示讓它打出的（例如綠色點到新的 g5 和只被「4」點過的 g4，
// 來得及的只有 g4）。結果不超過原本的算法（焦點 + 連接牌）。
func (s *state) timelyPlays(R int, t ident, plan []dep, touched []int) int {
	all := 1 + len(plan)
	budget := s.deck + max(s.hints-1, 0) + s.n
	if s.deck == 0 && s.final > 0 {
		budget = s.final - 1
	}
	if budget >= s.n*(int(t.rank())+1) {
		return all // 回合綽綽有餘
	}
	c := t.color()
	turn, n := 0, 0
	for r := s.stacks[c] + 1; r <= t.rank(); r++ {
		m := identOf(c, r)
		p, fresh := -1, true
		if m == t {
			p = R
		} else if i := slices.IndexFunc(plan, func(d dep) bool { return d.id == m }); i >= 0 {
			p = plan[i].player
		} else if id := s.alreadyGotten(s.me, s.me, m, nil); id >= 0 {
			p, fresh = s.holder(id), slices.Contains(touched, id) && !s.notes[id].willPlay && !s.holderKnowsPlayable(id)
		}
		if p < 0 {
			return all
		}
		// 他在 turn 之後的第一個回合（我後面第 k 位的回合是 k、k+n、k+2n…；我自己是 n、2n…）
		k := (p - s.me + s.n) % s.n
		if k == 0 {
			k = s.n
		}
		next := k
		if next <= turn {
			next += (turn - k + s.n) / s.n * s.n
			if next <= turn {
				next += s.n
			}
		}
		if next > budget {
			break
		}
		turn = next
		if fresh {
			n++
		}
	}
	return min(n, all)
}

// turnsLeft：我行動後牌堆剩 deck 張，之後每回合都抽牌的話，我後面第 k 位還有幾回合
// （再 deck 回合抽完，接著每人最後一回合，共 deck + n 回合）。
func (s *state) turnsLeft(k, deck int) int {
	if k > deck+s.n {
		return 0
	}
	return (deck+s.n-k)/s.n + 1
}

// teammateIdle：有隊友手上（我看得到的）沒有任何現在能打的牌。
func (s *state) teammateIdle() bool {
	for p, h := range s.hands {
		if p == s.me {
			continue
		}
		idle := true
		for _, id := range h {
			if s.playableNow(identOfCard(s.cards[id])) {
				idle = false
			}
		}
		if idle {
			return true
		}
	}
	return false
}

// mightPlay：我手上有牌可能是現在能打的牌。
func (s *state) mightPlay() bool {
	for _, id := range s.hands[s.me] {
		for _, i := range s.myPoss(id).list() {
			if s.playableNow(i) {
				return true
			}
		}
	}
	return false
}

// burnClue 挑一個不會造成誤解的拖延提示：先選讓對方確定某張已提示牌能打的重複提示，
// 再選對方會正確理解、也不點到垃圾的提示。
func (s *state) burnClue(evs []clueEval) (clueEval, bool) {
	if ev, ok := best(evs, func(e clueEval) bool { return e.kind == kindTempo && e.knowsPlay && !e.misleads }); ok {
		return ev, true
	}
	return best(evs, func(e clueEval) bool {
		if e.kind == kindChopMove && slices.Contains(e.touched, s.chop(e.target)) && (!s.willPlay(e.target) || s.deck > s.hints) {
			// 只標出他 chop 上的垃圾：他沒牌可打就會接著棄掉它（本來就會棄的那張），pace 照樣減少，白花一個提示；
			// 牌堆比提示多時也不用——提示撐不到牌堆抽完，早早拖延只是把提示耗光，之後照樣得棄牌
			// （Black 3 人局 10000 局 -0.05：兩人互點已完成顏色的垃圾拖延，或耗光提示後鎖手的人棄掉 critical）
			return false
		}
		return e.understood && e.bad == 0 && !e.misleads
	})
}

// posRec：Level 8 Positional Discard / Positional Misplay。from 在終局棄掉（或打錯）slot 位置上「不該棄」的牌，
// 要他之後、那個位置上有能打的牌（持有者自己還不知道）的最後 plays 位玩家盲打那個位置的牌
// （原文：「if two or more players have a playable card on the same slot, then the blind-play is always targeted
// at the final player with the playable card」）。每位玩家只在他之後的第一回合回應；輪回 from 就結束。
type posRec struct {
	from, slot, plays int
	cards             []int  // 每位玩家當時在 slot 位置的牌 ID（from 自己、或沒有那個位置的人是 -1）
	target            []bool // 我看得到的：那張牌當時能打、持有者還不知道（我自己的那張輪到我時再判斷）
	live              []bool // 那張牌當時能打（我自己的那張看不到，算能打）：打出它才可能是回應
	acted             []bool // 之後已經行動過的人
	done              int    // 已經回應（打出那張牌）的人數
}

// posExpected：P 這一手「該棄」的牌——大家都知道沒用的已提示牌（由左而右，myTrashSlot 的順序），否則 chop（publicChop）。
// 鎖手（沒有 chop、也沒有已知垃圾）回傳 -1，他棄什麼都不是 Positional Discard。
func (s *state) posExpected(P int) int {
	if i := slices.IndexFunc(s.hands[P], s.screamTrash); i >= 0 {
		return s.hands[P][i]
	}
	return s.publicChop(P, nil)
}

// detectPositional（Level 8，在棄牌 / 打錯的事件處理前呼叫）：P 棄掉或打錯牌 id（牌面 t）是不是 Positional Discard / Misplay。
//   - 只算沒被提示、沒被 Chop Move、沒有任何提示要他盲打的牌（finesse 的盲打打錯、盲打 Chop Moved 的牌都不算），
//     而且不是 critical（他看得到每一張還需要的牌，才知道自己沒被提示的牌都是垃圾或重複；棄掉 critical 是失誤）。
//   - 棄牌：不是他該棄的牌（已知垃圾或 chop），也不是提示本身就確定沒用的牌 → Positional Discard，一張盲打。
//   - 打錯：就是他該棄的那張（棄它不會被當成 Positional Discard）→ Positional Misplay，一張盲打；
//     不是那張（Positional Discard 也行得通，卻多花一個閃電）→ Double Positional Misplay，兩張盲打。
//
// 回應中的盲打（resp：s.pos 等的那張牌）不是新的 Positional Misplay。
func (s *state) detectPositional(e game.Event, resp bool) *posRec {
	if resp || e.Type == game.EvPlay || s.critical(identOfCard(e.Card)) {
		return nil
	}
	P, id := e.Player, e.Card.ID
	plays := 1
	switch {
	case e.Type == game.EvDiscard && !s.posDiscardLike(P, id):
		return nil
	case e.Type == game.EvMisplay:
		if !s.posMisplayLike(P, id) {
			return nil
		}
		if id != s.posExpected(P) {
			plays = 2
		}
	}
	pr := &posRec{from: P, slot: e.Slot, plays: plays, cards: make([]int, s.n), target: make([]bool, s.n), live: make([]bool, s.n), acted: make([]bool, s.n)}
	for q := range s.n {
		pr.cards[q] = -1
		if q != P && e.Slot < len(s.hands[q]) {
			c := s.hands[q][e.Slot]
			pr.cards[q] = c
			pr.live[q] = q == s.me
			if q != s.me {
				pr.target[q] = s.posTarget(c)
				t, _ := s.see(s.me, c)
				pr.live[q] = s.playableNow(t)
			}
		}
	}
	return pr
}

// posUnknown：P 的牌 id 可以拿來做 Positional Discard / Misplay：終局、沒被提示、沒被 Chop Move、沒被 finesse
// （或是大家都知道沒用的已提示牌——打錯它不可能是失誤），而且 P 有該棄的牌（不是鎖手）。
func (s *state) posUnknown(P, id int) bool {
	n := s.notes[id]
	return s.knows(lvEndGame) && s.endGame() && (!n.clued && !n.cm && !n.finessed || s.screamTrash(id)) && s.posExpected(P) >= 0
}

// posDiscardLike：P 棄掉牌 id 會被當成 Positional Discard（不看牌面是不是 critical）：posUnknown，
// 而且不是他該棄的牌、也不是提示本身就確定沒用的牌。
func (s *state) posDiscardLike(P, id int) bool {
	return s.posUnknown(P, id) && id != s.posExpected(P) && s.notes[id].explicit&s.useful() != 0
}

// posMisplayLike：P 打錯牌 id 會被當成 Positional Misplay（不看牌面是不是 critical）：posUnknown，而且提示 0 個
// （有提示時直接提示那張就好，原文的例子也是 0 個）、打錯後還不到三個閃電、沒有提示要他盲打、也不是他的
// finesse position（大家都看得到的最左邊那張沒被提示的牌）——打錯沒被提示的牌多半只是以為自己被 finesse
// （自我對局 5 人局：誤認成 Double Positional Misplay 又害兩個人盲打，一錯就是三個閃電）。
// 打錯大家都知道沒用的已提示牌不會是誤以為被 finesse，不看後兩項（原文：「the card misplayed for "no reason"」；
// 使用者回報 20261102-094044 t61：該棄的是已知垃圾 G1，棄它只是一般的棄牌，打錯它才叫得到 AI-2 同一位置的 G5）。
func (s *state) posMisplayLike(P, id int) bool {
	if !s.posUnknown(P, id) || s.hints != 0 || s.strikes >= game.MaxStrikes-1 {
		return false
	}
	return s.screamTrash(id) || !s.mayBlindPlay(P, id) &&
		slices.ContainsFunc(s.hands[P][:max(slices.Index(s.hands[P], id), 0)], func(c int) bool { n := s.notes[c]; return !n.clued && !n.cm })
}

// mayBlindPlay：有提示的解讀要 P 盲打這張牌 id——他打錯它可能只是 finesse 沒接好，不是 Positional Misplay。
// 只看要盲打的正是這張的解讀（Layered Finesse 會往右盲打，有 layer 的也算）：finesse 盲打的是 finesse position，
// 打錯更右邊的牌不會是在接它（使用者回報 20261105-175906 t57：提示 0 個，使用者打錯 chop 上的 R1，AI-3 的 slot 4 是 B5；
// AI-3 自己 t56 的黃色有「Y4，finesse 使用者 slot 1 的 Y3」的解讀，以前因此不當成 Positional Misplay、沒回應）。
func (s *state) mayBlindPlay(P, id int) bool {
	if s.mayBeFinessed(id) {
		return true
	}
	fin := func(d dep) bool { return d.player == P && d.finesse && (d.card == id || d.layers > 0) }
	for _, rec := range s.recs {
		for _, c := range append(slices.Clone(rec.cands), rec.fallback...) {
			if slices.ContainsFunc(c.deps, fin) {
				return true
			}
		}
	}
	return false
}

// posTarget：牌 c（我看得到）是 Positional Discard 可以叫打的牌：現在就能打，持有者自己還不知道
// （不是大家都知道能打的已提示牌，也不是被 finesse、本來就會盲打的牌）。
func (s *state) posTarget(c int) bool {
	t, ok := s.see(s.me, c)
	n := s.notes[c]
	return ok && s.playableNow(t) && !n.finessed && !(n.clued && (s.screamPlayable(c) || s.publicKnown(c)))
}

// posSafeTarget：給 Positional Discard 時，被叫打的那張（最後一位的牌 c）別處沒有已被拿到的同一張——
// 那張先打出，這張就成了重複，等到他回應時已經打不出去。只用在給的人挑位置：回應的人看不到自己的牌，
// 判斷「之後還有沒有人」時照 posTarget（否則他會以為自己可能有同一張而把後面的人排除，搶著回應）。
func (s *state) posSafeTarget(c int) bool {
	t, _ := s.see(s.me, c)
	return !s.gottenElsewhere(s.me, -1, t, c) && !s.maybeMine(t)
}

// posStep：有人在 Positional Discard / Misplay 之後行動（e，抽牌不算）：記下他有沒有回應；回應夠了、或輪回棄牌的人就結束。
func (s *state) posStep(e game.Event) {
	pr := s.pos
	if pr == nil || e.Type == game.EvDraw {
		return
	}
	if e.Player == pr.from {
		s.pos = nil
		return
	}
	if s.posResponse(e) {
		pr.done++
	}
	pr.acted[e.Player] = true
	if pr.done >= pr.plays {
		s.pos = nil
	}
}

// posResponse：e 是照 Positional Discard / Misplay 的盲打（別的提示不能拿它當證據）。那個位置上的牌在 Positional 當時就能打
// （live；我自己的牌我看不到，都算）才可能是回應——當時還不能打、後來才能打的牌只是剛好在同一個位置（使用者回報
// 20261105-175906 t57：使用者打錯 chop 上的 R1 叫 AI-3 的 B5，AI-2 接著在同一個位置打出 R3 之後才能打的 R4，AI-3 以為有人回應了）。
// 不要求持有者當時不知道（target）：旁觀者可能把它記成被 finesse 的牌，而持有者其實是在回應——那樣算的話旁觀者以為還差一張，
// 自己去盲打（自我對局 5 人局 seed 504 因此三閃電；5 人局 3000 局 -0.03）。
func (s *state) posResponse(e game.Event) bool {
	pr := s.pos
	return pr != nil && (e.Type == game.EvPlay || e.Type == game.EvMisplay) && e.Player != pr.from && e.Card.ID == pr.cards[e.Player] &&
		pr.live[e.Player]
}

// posWillRespond：p（不是我）輪到時會回應 Positional Discard / Misplay——那個位置上他有能打的牌，
// 而他之後到棄牌的人之前，有能打的牌的人不夠還需要的張數。
func (s *state) posWillRespond(p int) bool {
	pr := s.pos
	if pr == nil || p == s.me || p == pr.from || pr.acted[p] || !pr.target[p] {
		return false
	}
	later := 0
	for k := 1; (p+k)%s.n != pr.from; k++ {
		if pr.target[(p+k)%s.n] {
			later++
		}
	}
	return later < pr.plays-pr.done
}

// stepPositional（Level 8）：回應 Positional Discard / Misplay。還需要 k 張盲打，而我之後（到棄牌的人之前）那個位置上
// 有能打的牌的人不到 k 位，我就是「最後幾位」之一（在我之前該打的人沒打，表示他看到之後有人有；我看不到自己的牌，
// 他看得到）：盲打那個位置的牌。我那張不可能能打時不打。
func (s *state) stepPositional(t *turn) (game.Action, string, bool) {
	pr := s.pos
	if pr == nil || pr.from == s.me || pr.acted[s.me] {
		return game.Action{}, "", false
	}
	c := pr.cards[s.me]
	if c < 0 || s.holder(c) != s.me {
		return game.Action{}, "", false
	}
	later := 0
	for k := 1; (s.me+k)%s.n != pr.from; k++ {
		if pr.target[(s.me+k)%s.n] {
			later++
		}
	}
	// 我手上一定有的牌面（例如已確定的 B5，只剩那一張）不會是這張沒被提示的牌：只有它能打時，我這張不可能能打
	// （使用者回報 20261203-122801 t66：最後一輪，使用者棄 slot 1 做 Positional Discard，AI-1 新抽的 slot 1 筆記還留著
	// 自己 slot 4 那張確定的 B5，以為可能能打而盲打出 G1，沒打 B5）
	// （certainMine 只算已被拿到的牌，這張沒被拿到時那些牌面都在別張上）
	poss := s.myPoss(c)
	if !s.gotten(c) {
		for i, k := range s.certainMine() {
			if k > 0 {
				poss &^= 1 << ident(i)
			}
		}
	}
	if later >= pr.plays-pr.done || !slices.ContainsFunc(poss.list(), s.playableNow) {
		return game.Action{}, "", false
	}
	why := "回應 Positional Discard：盲打同一個位置的牌"
	if pr.plays == 2 {
		why = "回應 Double Positional Misplay：盲打同一個位置的牌"
	}
	return game.Play(slices.Index(s.hands[s.me], c)), why, true
}

// seesEvery（Level 8 Positional Discard 的前提）：我看得到每一張還需要的牌——每個還打得出去、還沒打出的牌面，
// 別人手上都有一張（或我手上有確定是它的已提示牌）。這時我其他的牌一定是垃圾或重複，棄哪一張都一樣。
func (s *state) seesEvery() bool {
	for _, t := range s.useful().list() {
		if s.discarded[t] >= t.copies() {
			continue // 已經拿不到（之後的牌面 dead，不在 useful 裡）
		}
		found := false
		for p, h := range s.hands {
			for _, id := range h {
				if p == s.me {
					u, ok := s.myPoss(id).single()
					found = found || ok && u == t && s.gotten(id)
				} else if c, ok := s.see(s.me, id); ok && c == t {
					found = true
				}
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// positionalTargets：我棄掉（或打錯）slot 位置的牌時，之後那個位置上有能打的牌（持有者還不知道）的玩家，依行動順序。
func (s *state) positionalTargets(slot int) []int {
	var out []int
	for k := 1; k < s.n; k++ {
		q := (s.me + k) % s.n
		if slot < len(s.hands[q]) && s.posTarget(s.hands[q][slot]) {
			out = append(out, q)
		}
	}
	return out
}

// positionalMove（Level 8 Positional Discard / Misplay 的給法）：終局、我看得到每一張還需要的牌（seesEvery）、
// 這一手本來就要棄牌時，改棄（或打錯）一個能叫人盲打的位置：
//   - Positional Discard：不是我該棄的牌（已知垃圾或 chop）的位置，之後有人那個位置上有能打的牌。
//   - Positional Misplay：只有我該棄的那張的位置有（棄它不會被當成 Positional Discard），而且提示 0 個
//     （有提示時棄牌換回的提示還能直接提示那張）、還能承受閃電、那張不可能能打。
//
// 每一種都要我那張牌不可能是 critical（看得到每一張還需要的牌就不會是）。沒有則 ok = false。
func (s *state) positionalMove(v game.PlayerView) (a game.Action, why string, ok bool) {
	// 前一個 Positional Discard / Misplay 還在等回應時不再給（只記得最新的一個，會打亂它）
	if !s.knows(lvEndGame) || s.pos != nil || !s.endGame() || !s.seesEvery() {
		return game.Action{}, "", false
	}
	exp := s.posExpected(s.me)
	if exp < 0 {
		return game.Action{}, "", false
	}
	// 被叫打的是那個位置上有能打的牌的最後一位
	aimed := func(slot int) bool {
		ts := s.positionalTargets(slot)
		return len(ts) > 0 && s.posSafeTarget(s.hands[ts[len(ts)-1]][slot])
	}
	for slot, id := range s.hands[s.me] {
		if !s.posDiscardLike(s.me, id) || !aimed(slot) || !s.posWorth(v, slot, false) {
			continue
		}
		if v.CanDiscard() {
			return game.Discard(slot), "Positional Discard：我看得到每一張還需要的牌，棄這個位置叫人盲打同一個位置的牌", true
		}
	}
	slot := slices.Index(s.hands[s.me], exp)
	if !positionalMisplay || !s.posMisplayLike(s.me, exp) || !aimed(slot) ||
		slices.ContainsFunc(s.myPoss(exp).list(), s.playableNow) || !s.posWorth(v, slot, true) {
		return game.Action{}, "", false
	}
	return game.Play(slot), "Positional Misplay：棄 chop 不會被當成 Positional Discard，故意打錯它叫人盲打同一個位置的牌", true
}

// posWorth：Positional Discard / Misplay（我棄掉或打錯 slot，misplay 表示打錯）推演起來不比普通棄牌（棄該棄的牌）差。
// 被叫的人要在他之後的第一回合盲打那張（我們的約定，大家才推得一致），可能逼他先打它、晚打別張而來不及；
// 普通棄牌換回一個提示，之後有人可以用提示讓持有者知道那張（`posRollout` 的揭露）。使用者回報 20261109-143312 t54：
// 只差 Y4、Y5、W5，牌堆 1 張、提示 0 個，AI-2 知道自己的 Y4、不知道 slot 1 的 W5，使用者知道 Y5。AI-1 的
// Positional Discard 叫 AI-2 先打 W5、抽走最後一張，Y4 要到最後一輪才打、Y5 來不及；普通棄牌的話 AI-2 先打 Y4，
// AI-3 用換回的提示點 W5，使用者打 Y5、AI-2 最後打 W5，滿分。
func (s *state) posWorth(v game.PlayerView, slot int, misplay bool) bool {
	ts := s.positionalTargets(slot)
	if len(ts) == 0 {
		return false
	}
	target := ts[len(ts)-1]
	tc, _ := s.see(s.me, s.hands[target][slot])
	return s.posRollout(v, target, tc, misplay) >= s.posRollout(v, -1, 0, false)
}

// posRollout：從我這一手棄牌（misplay 時打錯）推演到遊戲結束，回傳最多打得出幾張。還需要的牌都看得到（seesEvery）：
// 持有者知道的（共同筆記再扣掉他看得到的牌後確定（`holderView`）、或被 finesse 會盲打）直接能打，不知道的要有人花一個提示揭露（不抽牌）才能打。
// target >= 0 時是 Positional：他手上的 tc 一開始就算揭露，但他的第一回合一定打它。每一回合可以打能打的牌、
// 揭露別人的牌、拖延提示（牌堆還有牌）或棄牌，取打出最多的一條。比 endgameRollout 樂觀（之後的提示怎麼給都看得懂）。
func (s *state) posRollout(v game.PlayerView, target int, tc ident, misplay bool) int {
	type card struct {
		p      int
		t      ident
		hidden int // 揭露用的位元，-1 = 持有者本來就知道
	}
	var cards []card
	var start uint32
	forced := -1
	mine := s.certainMine()
	for p, h := range s.hands {
		for _, id := range h {
			var t ident
			var ok bool
			if p == s.me {
				t, ok = s.myPoss(id).single()
			} else {
				t, ok = s.see(s.me, id)
			}
			if !ok || s.trash(t) || s.notes[id].bad || p == s.me && !s.gotten(id) {
				continue
			}
			c := card{p: p, t: t, hidden: -1}
			if u, one := s.holderView(id, mine).single(); p != s.me && !s.notes[id].finessed && !(one && u == t) {
				c.hidden = len(cards)
				if p == target && t == tc && forced < 0 {
					forced = len(cards)
					start |= 1 << c.hidden
				}
			}
			cards = append(cards, c)
		}
	}
	if len(cards) > 30 {
		return 0
	}
	type pos struct {
		stacks                   [game.NumColors]game.Rank
		hints, deck, final, turn int
		shown                    uint32
		forced                   bool
	}
	score := func(st [game.NumColors]game.Rank) int {
		n := 0
		for _, c := range s.colors {
			n += int(st[c])
		}
		return n
	}
	memo := map[pos]int{}
	var best func(q pos) int
	// next：q.turn 那位行動後推進到下一回合（draw：抽牌）
	next := func(q pos, draw bool) int {
		before := q.deck
		if draw {
			q.deck = max(q.deck-1, 0)
		}
		switch {
		case q.final > 0:
			q.final--
		case before > 0 && q.deck == 0:
			q.final = s.n
		}
		q.turn = (q.turn + 1) % s.n
		return best(q)
	}
	best = func(q pos) int {
		if q.final == 0 {
			return score(q.stacks)
		}
		if r, ok := memo[q]; ok {
			return r
		}
		p := (s.me + q.turn) % s.n
		play := func(t ident) int {
			r := q
			r.stacks[t.color()] = t.rank()
			if t.rank() == game.MaxRank && r.hints < game.MaxHints {
				r.hints++
			}
			return next(r, true)
		}
		r := -1
		if q.forced && p == target {
			q.forced = false
			r = play(tc)
		} else {
			for _, c := range cards {
				if c.t.rank() != q.stacks[c.t.color()]+1 {
					continue
				}
				if c.p == p && (c.hidden < 0 || q.shown&(1<<c.hidden) != 0) {
					r = max(r, play(c.t))
				}
				if c.p != p && c.hidden >= 0 && q.shown&(1<<c.hidden) == 0 && q.hints > 0 {
					u := q
					u.hints--
					u.shown |= 1 << c.hidden
					r = max(r, next(u, false))
				}
			}
			if q.hints > 0 && q.deck > 0 {
				u := q
				u.hints--
				r = max(r, next(u, false))
			}
			if q.hints < game.MaxHints || r < 0 {
				u := q
				u.hints = min(u.hints+1, game.MaxHints)
				r = max(r, next(u, true))
			}
		}
		memo[q] = r
		return r
	}
	q := pos{stacks: s.stacks, hints: v.Hints, deck: v.DeckSize, final: v.FinalTurnsLeft, shown: start, forced: target >= 0}
	if !misplay {
		q.hints = min(q.hints+1, game.MaxHints)
	}
	if q.deck == 0 && q.final < 0 {
		q.final = s.n // 測試直接清空牌堆時沒有設定最後一輪
	}
	return next(q, true) - score(s.stacks)
}

// positionalMisplay：給 Positional Misplay（要花一個閃電）。
var positionalMisplay = true

// positionalWhy：這一手的理由是 Positional Discard / Misplay（故意棄 / 打錯那個位置）。
func positionalWhy(why string) bool { return strings.HasPrefix(why, "Positional") }

// distributionCands（Level 8 The Distribution Clue）：終局中，照一般解讀沒有任何可能的提示，焦點每種有用的可能
// 都和別人手上已被拿到的牌重複（Good Touch 排除了它們）——是刻意違反 Good Touch，把那位隊友手上的牌分一張給
// 接收者打（他手上要打的牌太多、來不及在遊戲結束前打完，Team Distribution Principle）。
// 照 hanabi-bot：焦點只要有一種有用、不重複的可能就不是。回傳那些重複的牌面當解讀；不是時回傳 nil。
func (s *state) distributionCands(giver, R int, it *interp) []cand {
	if !s.knows(lvEndGame) || !s.endGame() || len(it.newCards) == 0 || it.tempo {
		return nil
	}
	// 重複的那張要在接收者以外的人手上（接收者自己的已提示牌和焦點重複是違反 Good Touch，不是分擔），
	// 大家都看得出它是 t（接收者看得到，或共同筆記確定），在給提示者手上時要他也知道（giverMayKnow）
	dup := func(t ident) bool {
		for q, h := range s.hands {
			if q == R {
				continue
			}
			for _, id := range h {
				if !s.live(id) || !s.knowsFinessed(giver, id) {
					continue
				}
				c, ok := s.see(R, id)
				if u, one := s.possOf(id).single(); !ok && one {
					c, ok = u, true
				}
				if ok && c == t && (q != giver || s.giverMayKnow(R, id, t)) {
					return true
				}
			}
		}
		return false
	}
	var out []cand
	for _, t := range (it.explicit[it.focus] & s.useful()).list() {
		if s.remainingFor(R, t) <= 0 {
			continue
		}
		if !dup(t) {
			return nil
		}
		out = append(out, cand{id: t})
	}
	return out
}

// distributionWorth（Level 8 Team Distribution Principle）：給接收者 R 打 t 的 Distribution Clue 值得給——
// 他的每種解讀都能立刻打，而手上有已被拿到的 t 的隊友（不是我）要打的牌比他剩下的回合多。
func (s *state) distributionWorth(R int, it interp, t ident) bool {
	if !it.distribution || slices.ContainsFunc(it.cands, func(c cand) bool { return !s.playableNow(c.id) }) {
		return false
	}
	for k := 1; k < s.n; k++ {
		q := (s.me + k) % s.n
		if q == R || !slices.ContainsFunc(s.hands[q], func(id int) bool { c, _ := s.see(s.me, id); return s.live(id) && c == t }) {
			continue
		}
		need := 0
		for _, id := range s.hands[q] {
			if c, _ := s.see(s.me, id); s.live(id) && !s.trash(c) {
				need++
			}
		}
		if need > s.turnsLeft(k, s.deck) {
			return true
		}
	}
	return false
}

// distributedAway：牌面 t 已經用 Distribution Clue 分給 p 以外的人打（他手上有 Distribution Clue 的焦點、筆記確定是 t），
// p 手上的那張就留到最後再打（Team Distribution Principle：讓那人分擔）。
func (s *state) distributedAway(p int, t ident) bool {
	for q, h := range s.hands {
		if q == p {
			continue
		}
		for _, id := range h {
			if u, ok := s.notes[id].poss.single(); ok && u == t && s.notes[id].dist {
				return true
			}
		}
	}
	return false
}
