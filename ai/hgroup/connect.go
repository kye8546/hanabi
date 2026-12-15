// 連接牌：一個 play clue 要能打出所需的 prompt / finesse（connect），以及之後追蹤它們有沒有兌現（checkDeps）。
// Level 2 的多重連接（Double Prompt / Finesse、Reverse Finesse、Self-Finesse）都在這裡的分支裡。

package hgroup

import (
	"math/bits"
	"slices"

	"hanabi/game"
)

// connect 找出讓 t 能打出所需的連接牌。已被拿到且確定的牌不需要動作；
// 其餘依序找 prompt（優先）或 finesse。Level 1 只允許一個 prompt 或 finesse；
// Level 2 允許多個（Double Prompt / Double Finesse / Prompt + Finesse）。連接牌不必照座位順序：
// 要先等後面的人打出前一張的人，和 Reverse Finesse 的接收者一樣先等（他的牌還不能打，不算沒接 finesse）——
// 例如 w5 要後面那位盲打 w2、前面那位再打 w3、w4（原文沒有這種限制；Level 20 的 Out-of-Order Finesse 是另一回事）。
// 但不讓排在接收者前面的人等接收者自己先打連接牌（接收者的 self-prompt / self-finesse 只在沒有其他解讀時才成立，
// 大家對它沒有共識；放寬後實測會讓人照這種計畫盲打而打錯）。
func (s *state) connect(obs, giver, R, focus int, t ident) ([]dep, bool) {
	if s.trash(t) {
		return nil, false
	}
	deps, ok := s.connectWith(obs, giver, R, focus, t, false)
	// Bluff Seat 的人自己反正也要盲打時，別人的 Layered Finesse 不優先於他（bluffSeatFirst）
	if ok && s.bluffSeatFirst(obs, giver, R, t) && slices.ContainsFunc(deps, func(d dep) bool { return d.player == obs && d.finesse }) &&
		slices.ContainsFunc(deps, func(d dep) bool { return d.player != obs && d.layers > 0 }) {
		if alt, ok2 := s.connectWith(obs, giver, R, focus, t, true); ok2 {
			return alt, true
		}
	}
	return deps, ok
}

func (s *state) connectWith(obs, giver, R, focus int, t ident, bluffFirst bool) ([]dep, bool) {
	var deps []dep
	used := append([]int{focus}, s.sameClue...)
	pos := func(p int) int { return (p - giver + s.n) % s.n }
	c := t.color()
	for r := s.stacks[c] + 1; r < t.rank(); r++ {
		m := identOf(c, r)
		if s.alreadyGotten(obs, giver, m, used) >= 0 {
			continue
		}
		// Prompts > Finesses：已提示的牌（包括接收者自己的，self-prompt）優先於 finesse
		d, took, found := s.findPrompt(obs, giver, m, used)
		if !found {
			if d, took, found = s.findFinesse(obs, giver, R, m, used, deps, bluffFirst); !found {
				return nil, false
			}
		}
		if len(deps) > 0 && !s.knows(lvMultiConnect) {
			return nil, false // 雙重 prompt / finesse 是 Level 2
		}
		if d.finesse && d.player != R && slices.ContainsFunc(deps, func(o dep) bool { return o.player == R && pos(d.player) < pos(R) }) {
			return nil, false // 他排在接收者前面，卻要等接收者自己先打連接牌才盲打
		}
		deps = append(deps, d)
		used = append(used, took...)
	}
	return deps, true
}

// connectRec 為已發生的提示 rec 重新找連接牌：同一個提示點到的新牌不能當焦點的連接牌
// （delayed play clue 只能接之前就被拿到的牌；當時它們也還沒被提示）。
func (s *state) connectRec(rec *clueRec, obs int, t ident) ([]dep, bool) {
	defer s.saveSim()()
	s.sameClue = rec.fresh
	s.free = rec.free
	s.clueSeq = rec.seq
	s.noSelfLayer = rec.noSelfLayer
	return s.connect(obs, rec.giver, rec.target, rec.focus, t)
}

// alreadyGotten 回傳（obs 角度）連接牌 m 是否已經有人會打、不需要 prompt / finesse：
// 某張被拿到的牌筆記確定是 m，或持有者本來就會打它（已知可打、或是 play clue 的焦點）、而且它可能是 m
// （obs 看得到時必須真的是 m）。本來就會打的牌不算 prompt。
// 給提示者看不到自己的牌，所以他手上的牌只有筆記確定是 m 才算。exclude 是焦點與這條連接已用到的牌。
func (s *state) alreadyGotten(obs, giver int, m ident, exclude []int) int {
	for pl, h := range s.hands {
		for _, id := range h {
			if slices.Contains(exclude, id) || slices.Contains(s.skipCards, id) || !s.live(id) {
				continue
			}
			p := s.possOf(id)
			if pl == giver {
				// 給提示者看不到自己的牌：他自己的已提示牌，只有在別人也看得出他知道是 m 時才會被當成連接牌。
				// 就算看得到它實際就是 m，他不知道就不可能靠它，那就是 finesse / prompt 別人
				// （Level 10 Sarcastic Finesse：「the duplicated card in your own hand must be unknown. Otherwise,
				// the clue receiver will simply think that the clued card is the next card in the suit」）。
				// 我是給提示者時，我對自己牌的私下推論（筆記）別人不一定推得出，不能拿來當大家的共識
				if obs == giver {
					if t, ok := p.single(); ok && t == m {
						return id
					}
					continue
				}
				t, ok := s.see(obs, id)
				if !ok && pl == s.me {
					t, ok = p.single() // 我是給提示者：他看得到我這張，我的推論確定的話就是它
				}
				if ok {
					if t == m && p.has(m) && s.giverMayKnow(obs, id, m) {
						return id
					}
				} else if s.optimistic && giver == s.me && obs != s.me && p.has(m) && s.mineCanBe(id, m) {
					// 我是給提示者、在模擬接收者：他看得到我這張，我看不到，它可能就是 m
					return id
				}
				continue
			}
			if t, ok := s.see(obs, id); ok && t != m {
				continue // obs 和給提示者都看得到它不是 m（筆記可能被推論錯），不會拿它當連接牌
			}
			if t, ok := p.single(); ok && t == m {
				return id
			}
			if p.has(m) && (s.holderKnowsPlayable(id) || s.notes[id].willPlay) {
				if t, ok := s.see(obs, id); ok && t == m {
					return id
				} else if !ok && s.mineCanBe(id, m) {
					s.ownMaybe = s.ownMaybe || pl == s.me
					return id
				}
			}
		}
	}
	return -1
}

// findPrompt：從給提示者的下一位開始，第一位手上有「可能是 m 的被提示牌」的玩家，
// 取他最左邊那張（used 是這條連接已用到的牌；Double Prompt 由左而右）。
// 「Prompts > Finesses」是第一人稱的規則：obs 看得到那張不是 m 時，給提示者也看得到，
// 就不是要 prompt 它，跳過繼續找。took 是這個連接用掉的牌。
func (s *state) findPrompt(obs, giver int, m ident, used []int) (d dep, took []int, ok bool) {
	for k := 1; k < s.n; k++ {
		p := (giver + k) % s.n
		for _, id := range s.promptOrder(p) {
			n := s.notes[id]
			if slices.Contains(used, id) || slices.Contains(s.notPrompt, id) || slices.ContainsFunc(s.notPromptAs, func(b dep) bool { return b.card == id && b.id == m }) || !n.clued || !s.possOf(id).has(m) || n.willPlay || s.holderKnowsPlayable(id) ||
				s.freeChoiceFinesse(obs, id, m) {
				continue
			}
			// 看得到它不是 m（或我推得出自己的牌不是 m）：給提示者也看得到，不會想 prompt 它，
			// 跳過它繼續找（同一人的下一張已提示牌，最後才是 finesse）
			if t, ok := s.see(obs, id); ok && t != m || !ok && !s.mineCanBe(id, m) {
				if ok && s.knows(lvHiddenFinesse) {
					if d, took, ok := s.hiddenFinesse(obs, p, id, t, m, used); ok {
						return d, took, true
					}
					if d, took, ok := s.layeredPrompt(obs, p, id, t, m, used); ok {
						return d, took, true
					}
				}
				continue
			}
			return dep{player: p, card: id, id: m}, []int{id}, true
		}
	}
	return dep{}, nil, false
}

// promptOrder 是 p 的已提示牌被 prompt 時的先後：由左而右。Level 5 Prompts in Multi-Color Variants：
// 彩虹等多色變體中，正向資訊（點到它的提示值）多的先（例如「紅色 + 3」先於只有「紅色」的牌），一樣多才由左而右；
// 負向資訊不算（原文：Players are not supposed to use information from negative clues）。
func (s *state) promptOrder(p int) []int {
	h := s.hands[p]
	if !s.knows(lvMultiPrompt) || !s.multiColor() {
		return h
	}
	h = slices.Clone(h)
	info := func(id int) int { return bits.OnesCount16(s.notes[id].hinted) }
	slices.SortStableFunc(h, func(a, b int) int { return info(b) - info(a) })
	return h
}

// hiddenFinesse（Level 5 The Hidden Finesse）：p 會把已提示的牌 id 當成 m 打出（他看不到它其實是 t）。t 現在就能打、
// 他也沒有其他可能是 m 的已提示牌時，打出後他就知道 m 在提示當下的 finesse position——obs 看得到那裡確實是 m，
// 這就是給提示者的意思（m 被 t「藏住」了）。
func (s *state) hiddenFinesse(obs, p, id int, t, m ident, used []int) (dep, []int, bool) {
	if !s.playableNow(t) {
		return dep{}, nil, false
	}
	for _, o := range s.hands[p] {
		if o != id && !slices.Contains(used, o) && s.notes[o].clued && s.notes[o].poss.has(m) {
			return dep{}, nil, false // 打出後他會先改打這張（stepDep）
		}
	}
	fp := s.finesseSlot(p, append(slices.Clone(used), id))
	if fp < 0 {
		return dep{}, nil, false
	}
	if u, ok := s.see(obs, fp); !ok || u != m {
		return dep{}, nil, false
	}
	return dep{player: p, card: id, id: m, layers: 1}, []int{id, fp}, true
}

// layeredPrompt（Level 5，Hidden Finesse 的道理用在 prompt 上）：p 會把已提示的牌 id 當成 m 打出，它其實是現在就能打的 t；
// 打出後他知道不是 m，承諾移到他下一張可能是 m 的已提示牌（stepDep），obs 看得到那張確實是 m——給提示者要的是那張，
// id 只是 layer。連接記在他第一張會打的 id 上（和 Layered Finesse 一樣），打出 t 時這個解讀照樣成立
// （Clandestine Finesse 的道理：接收者要給他機會接著打下一張；使用者回報 20261111-110655：「5」點 AI-1 的 G5，
// AI-2 被「4」點到的是 R4、G4，以前 AI-1 把 G5 的 prompt 直接記在 G4 上，AI-2 先打出 R4 就以為證明是 R5，t42 打錯 G5）。
func (s *state) layeredPrompt(obs, p, id int, t, m ident, used []int) (dep, []int, bool) {
	if !s.playableNow(t) {
		return dep{}, nil, false
	}
	next := -1
	for _, ok := range []func(n *note) bool{
		func(n *note) bool { return n.poss.has(m) },
		func(n *note) bool { return !n.bad && n.explicit.has(m) },
	} {
		for _, o := range s.hands[p] {
			if n := s.notes[o]; o != id && n.clued && ok(n) {
				next = o
				break
			}
		}
		if next >= 0 {
			break
		}
	}
	if next < 0 || slices.Contains(used, next) || s.notes[next].willPlay || s.holderKnowsPlayable(next) {
		return dep{}, nil, false
	}
	if u, ok := s.see(obs, next); !ok || u != m {
		return dep{}, nil, false
	}
	return dep{player: p, card: id, id: m, layers: 1}, []int{id, next}, true
}

// finesseSlot 是 p 的 finesse position，跳過這條連接已用到的牌（Double Finesse 時同一人的下一張）。
// Level 2–4：他手上已有之前的提示 finesse 的牌還沒打時，不再 finesse 他後面的牌
// （同一人排隊盲打不同提示的牌是 Level 5 的 Queued Finesse）。
func (s *state) finesseSlot(p int, used []int) int {
	for _, id := range s.hands[p] {
		if slices.Contains(used, id) || slices.Contains(s.touchedNow, id) || s.clueSeq > 0 && s.notes[id].drawn > s.clueSeq {
			continue
		}
		if n := s.notes[id]; n.finessed && !n.clued && s.knows(lvMultiConnect) && !s.knows(lvQueuedFinesse) {
			return -1
		}
		if !s.gotten(id) || slices.Contains(s.unclaimed, id) {
			return id
		}
	}
	return -1
}

// findFinesse 找 finesse position 上是 m 的玩家。看得到的優先；都看不到時，才推定是看不到的那位（通常是 obs 自己）。
// Level 1 只找給提示者與接收者之間（不含兩者）的玩家。Level 2 加上接收者之後的玩家（Reverse Finesse），
// 最後才是接收者自己（Self-Finesse 只在沒有其他可能時才成立）。s.skipFinesse 是這次提示已經輪過、沒有盲打的人。
// Level 5 The Layered Finesse：finesse position 上是別張現在就能打的牌時，他盲打出它後會繼續盲打下一張，
// 所以 m 也可以在它後面（layer 都要能打）。took 是這個連接用掉的牌（含 layer）。
// bluffFirst（Level 11，bluffSeatFirst）：obs 坐在 Bluff Seat、焦點是合法的 Bluff 目標時，別人的 Layered Finesse 不優先於他自己。
func (s *state) findFinesse(obs, giver, R int, m ident, used []int, prior []dep, bluffFirst bool) (d dep, took []int, ok bool) {
	var order []int
	for k := 1; k < s.n; k++ {
		p := (giver + k) % s.n
		if p == R {
			if !s.knows(lvReverseFinesse) {
				break
			}
			continue
		}
		order = append(order, p)
	}
	if s.knows(lvSelfFinesse) {
		order = append(order, R)
	}
	var unknown *dep
	for _, p := range order {
		if slices.Contains(s.skipFinesse, p) {
			continue
		}
		fp := s.finesseSlot(p, used)
		if fp < 0 {
			continue
		}
		if t, ok := s.see(obs, fp); ok {
			if t == m {
				return dep{player: p, card: fp, id: m, finesse: true}, []int{fp}, true
			}
			// 接收者自己的 Self-Finesse 沒有 layer（Bob is Lazy：他盲打出 layer 就會以為焦點接在它後面）。旁觀者看到接收者
			// finesse position 後面藏著那張，也不能拿它優先於自己看不到的 finesse position（使用者回報 20261103-122248：
			// 「4」點 AI-2 的 y4，AI-1 的 slot 1–4 是 w1、y1、y2、y3；AI-1 看到 AI-2 的 b1 後面是 y3，以為 y3 是她的事）
			// 例外（Layered Self-Finesse）：同色的前一張由別人盲打（他盲打出來就證明了顏色），接收者盲打出接不上的 layer
			// 就知道要繼續盲打（provenColor）。使用者回報 20261124-123604：「3」點 AI-1 的 G3，AI-2 的 finesse position 是 G1，
			// AI-1 的 finesse position 是 Y1、後面是 G2，AI-3 以為 G2 在自己的 finesse position 而盲打錯 B2——
			// 原文 Layered Finesse：看得出可能是別人的 Layered Finesse 時「must wait and see」
			if p == R && !(obs != R && !s.noSelfLayer && s.provenColor(R, m, prior)) {
				continue
			}
			if bluffFirst && unknown != nil && unknown.player == obs {
				continue // 他自己的 finesse position 優先（bluffSeatFirst）
			}
			if d, took, ok := s.layered(obs, giver, p, fp, t, m, used); ok {
				return d, took, true
			}
			continue
		}
		if p == s.me && !s.myPoss(fp).has(m) {
			continue // 我推得出自己的 finesse position 不是 m（看得到它的人更知道）
		}
		if !s.notes[fp].explicit.has(m) {
			continue // 提示資訊（負向）排除了 m：持有者自己也知道，不會以為是他（自我對局 4 人局 seed 51：手上沒有黃牌的人不會被 finesse 成 y3）
		}
		if p == s.me && obs != s.me && s.assumeMine {
			return dep{player: p, card: fp, id: m, finesse: true}, []int{fp}, true
		}
		if unknown == nil {
			unknown = &dep{player: p, card: fp, id: m, finesse: true}
		}
	}
	if unknown != nil {
		return *unknown, []int{unknown.card}, true
	}
	return dep{}, nil, false
}

// provenColor：m 那一色的前一張連接，是接收者 R 以外的人盲打（finesse）出來的——他盲打出來之後，接收者就知道焦點是這一色，
// 自己盲打出別色的牌時認得出是 layer（Layered Self-Finesse）。
func (s *state) provenColor(R int, m ident, prior []dep) bool {
	return s.knows(lvLayeredFinesse) && slices.ContainsFunc(prior, func(d dep) bool {
		return d.player != R && d.finesse && d.id.color() == m.color() && d.id.rank() < m.rank()
	})
}

// layered（Level 5 The Layered Finesse）：p 的 finesse position fp 是別張牌 t，往右找 m——中間的 layer 都要現在就能打、
// 互不相同（依序盲打出來都會成功），也不是 m 的同色牌（那是這條連接本身的牌）。他看不到自己的牌，第一張盲打的仍是 fp。
func (s *state) layered(obs, giver, p, fp int, t, m ident, used []int) (dep, []int, bool) {
	if !s.knows(lvLayeredFinesse) {
		return dep{}, nil, false
	}
	took := []int{fp}
	var seen idSet
	for {
		if !s.playableNow(t) || seen.has(t) || t.color() == m.color() || s.gottenElsewhere(obs, giver, t, took[len(took)-1]) {
			return dep{}, nil, false
		}
		seen |= setOf(t)
		next := s.finesseSlot(p, slices.Concat(used, took))
		if next < 0 {
			return dep{}, nil, false
		}
		u, ok := s.see(obs, next)
		if !ok {
			return dep{}, nil, false
		}
		took = append(took, next)
		if u == m {
			return dep{player: p, card: fp, id: m, finesse: true, layers: len(took) - 1}, took, true
		}
		t = u
	}
}

// gottenElsewhere：obs 看得到 card 以外有一張被拿到的 t（例如別人已提示、確定的 r4）。layer 是它的話，那人先打出它，
// layer 就打不出去；layer 先打出，那張就成了重複的牌、持有者依 Good Touch 不會知道——給提示者不會這樣 layered finesse。
// obs 自己手上推得出確定是 t 的已提示牌也算（使用者回報 20261104-103824 t6：AI-2 推得出自己被「1」點到的是 r1，
// 卻用綠色要使用者盲打 layer r1 再打 g1；使用者打出 r1 後 AI-2 那張成了重複，AI-1 也看得到 r1 已被拿到，
// 不認得這個 Layered Finesse，把綠牌當 g1 打錯）。
// 給提示者自己手上的牌，他看不到，只在他可能知道是 t 時才算（使用者回報 20261105-113110 t25：使用者用白色點 AI-1 的 W2，
// 要 AI-2 先盲打 layer G1 再打 W1；使用者被綠色救下的牌其實是 G1，他自己不知道，AI-1 以前因此不認得這個 Layered Finesse，
// t29 又用白色直接點 AI-2 的 W1）。giver < 0 表示不看給提示者。
func (s *state) gottenElsewhere(obs, giver int, t ident, card int) bool {
	for _, h := range s.hands {
		for _, id := range h {
			if id == card || !s.gotten(id) {
				continue
			}
			if q := s.holder(id); q == giver && q != obs && !s.giverMayKnow(obs, id, t) {
				continue
			}
			if u, ok := s.see(obs, id); ok && u == t {
				return true
			}
			if s.holder(id) == obs {
				if u, ok := s.deduce(obs, id).single(); ok && u == t {
					return true
				}
			}
		}
	}
	return false
}

// depCards：照這個連接會被打出的牌——第一張 d.card，加上後面 d.layers 張還沒被拿到的牌（Level 5 的 layer 與真正的牌）。
func (s *state) depCards(d dep) []int {
	out := []int{d.card}
	for range d.layers {
		next := s.finesseSlot(d.player, out)
		if next < 0 {
			break
		}
		out = append(out, next)
	}
	return out
}

// markDep 在被 prompt / finesse 的牌上寫筆記。
// 筆記本來就和要寫的一樣（例如之前的提示已經讓它確定是 w2、要打出）時不算這個提示改的：撤銷這個提示的筆記
// （Bluff、連接失敗、打錯後重置）時才不會連之前的推論一起抹掉（使用者回報 20261106-144321：t12 的 Bluff 讓 AI-1 知道
// slot 5 是 W2，t21 的「4」有解讀要 prompt 它，t22 認定「4」是 Bluff、撤掉它的連接筆記時把 W2 也洗掉，
// 中間的牌再由左而右配成 slot 4 = W2、slot 5 = W3，t32 打錯）。
func (s *state) markDep(rec *clueRec, d dep) {
	n := s.notes[d.card]
	n.layerAlt = s.promptLayers(d)
	same := n.poss == setOf(d.id) && n.willPlay && (!d.finesse || n.finessed && n.finRec != nil)
	n.poss = setOf(d.id)
	n.willPlay = true
	if d.finesse {
		s.got(d.card, rec.giver)
		n.finessed, n.finRec = true, rec
	}
	if !same {
		rec.changed = append(rec.changed, d.card)
	}
}

// promptLayers：prompt 持有者的已提示牌 d.card 當成 d.id 時，持有者分不出是一般的 prompt，還是它其實是現在就能打的別張、
// 承諾接著移到他下一張可能是 d.id 的已提示牌（Level 5 Layered Prompt，layeredPrompt）——兩種情況給提示者都會這樣給。
// 他還有那樣的另一張已提示牌時，回傳這張可能是的、現在就能打的牌面（note.layerAlt）：筆記照樣記成 d.id（照它行動），
// 但 Good Touch 不拿它把 d.id 從另一張排除，否則另一張會被推成那張能打的牌而打出。使用者回報 20261117-181940 t44：
// AI-3 被「4」點到的是 W4（slot 1）、R4（slot 4），紅色點使用者的 R5 要 prompt R4，AI-3 把 slot 1 記成 R4、slot 4 推成 W4，
// 打出最後一張 R4 而打錯。直接把 layer 的牌面放進筆記也能修，但之後要 prompt 那個牌面的提示會以為可能是這張，變得不清楚。
func (s *state) promptLayers(d dep) idSet {
	if d.finesse || !s.knows(lvHiddenFinesse) {
		return 0
	}
	var layer idSet
	for _, i := range s.notes[d.card].poss.list() {
		if i != d.id && s.playableNow(i) {
			layer |= setOf(i)
		}
	}
	if layer == 0 {
		return 0
	}
	for _, o := range s.hands[d.player] {
		if n := s.notes[o]; o != d.card && n.clued && !n.willPlay && n.poss.has(d.id) {
			return layer
		}
	}
	return 0
}

// selfMark：每種解讀都要 who 自己同一張牌（self-prompt，或 Level 2 的 self-finesse）時，那張牌就是連接牌。
func (s *state) selfMark(rec *clueRec, who int) {
	card, fin := -1, false
	var ids idSet
	for _, c := range rec.cands {
		i := slices.IndexFunc(c.deps, func(d dep) bool { return d.player == who })
		if i < 0 || !s.knows(lvMultiConnect) && len(c.deps) != 1 {
			return
		}
		d := c.deps[i]
		if card >= 0 && d.card != card {
			return
		}
		card, fin = d.card, d.finesse
		ids |= setOf(d.id)
	}
	if card < 0 || s.holder(card) != who {
		return
	}
	n := s.notes[card]
	p := n.poss & ids
	if p&s.useful() == 0 {
		// 舊筆記剩下的牌面都已打出（例如之前升格的解讀要它是 b3，b3 後來被別人打出了）：照提示資訊重算
		p = n.explicit & ids
	}
	if q := p & s.useful(); q != 0 {
		p = q
	}
	if p == 0 {
		return
	}
	n.poss = p
	if fin {
		s.got(card, rec.giver)
		n.finessed, n.willPlay, n.finRec = true, true, rec
	}
	rec.changed = append(rec.changed, card)
}

// markCommon：我是接收者、看不到焦點牌時，每種解讀都要同一張別人的牌被 finesse，
// 那張牌就確定被 finesse 了（看得到焦點牌的人也會照 plan 寫下同樣的筆記），之後大家的 finesse position 才一致。
// 「每種解讀」只算我對焦點的筆記還容許的：例如我數到三張 Y1 都在別人手上，我的黃牌就不是直接能打的 Y1，
// 只剩「Y2，finesse P1 的 Y1」——P1 那張就確定被 finesse 了（看得到我這張的人本來就知道）。
func (s *state) markCommon(rec *clueRec) {
	if !s.knows(lvMultiConnect) || len(rec.cands) == 0 || rec.bluffBy > 0 {
		return // Level 11：還可能是 Bluff（不需要別人盲打）時不算每種解讀都要
	}
	cands := rec.cands
	if n, ok := s.note(rec.focus); ok && s.holder(rec.focus) == s.me {
		if cs := slices.DeleteFunc(slices.Clone(cands), func(c cand) bool { return !n.poss.has(c.id) }); len(cs) > 0 {
			cands = cs
		}
	}
	for _, d := range cands[0].deps {
		if !d.finesse || d.player == s.me || s.notes[d.card].finessed {
			continue
		}
		ids := setOf(d.id)
		all := true
		for _, c := range cands[1:] {
			i := slices.IndexFunc(c.deps, func(o dep) bool { return o.card == d.card && o.finesse })
			if i < 0 {
				all = false
				break
			}
			ids |= setOf(c.deps[i].id)
		}
		if !all || s.holder(d.card) != d.player {
			continue
		}
		n := s.notes[d.card]
		if p := n.poss & ids; p != 0 {
			n.poss = p
		}
		s.got(d.card, rec.giver)
		n.finessed, n.willPlay, n.finRec = true, true, rec
		rec.changed = append(rec.changed, d.card)
	}
	// prompt 也一樣：每種解讀都要同一張別人的已提示牌被 prompt，它的筆記就是那幾種牌面（看得到焦點的人照 plan 寫下）。
	// 以前只寫 finesse，接收者一直不知道被 prompt 的牌是哪張（使用者回報 20261214-174221：t17 黃色確定 AI-3 的「4」是 Y4，
	// 只剩「finesse AI-1 的 Y2、prompt AI-2 的 Y3」，AI-3 仍把 AI-2 那張記成 Y3–Y5，t19 AI-2 Sarcastic Discard 它時認不出來）
	for _, d := range cands[0].deps {
		if d.finesse || d.layers > 0 || d.player == s.me || s.holder(d.card) != d.player {
			continue
		}
		ids := setOf(d.id)
		all := true
		for _, c := range cands[1:] {
			i := slices.IndexFunc(c.deps, func(o dep) bool { return o.card == d.card && !o.finesse && o.layers == 0 })
			if i < 0 {
				all = false
				break
			}
			ids |= setOf(c.deps[i].id)
		}
		n := s.notes[d.card]
		if p := n.poss & ids; all && p != 0 && p != n.poss {
			n.poss = p
			rec.changed = append(rec.changed, d.card)
		}
	}
}

type depStatus int

const (
	depPending depStatus = iota
	depDone
	depFail
	depPeel // 照預期盲打出一張 layer（還在等真正的牌）
	depGone // Level 5：他從別張牌打出了這張（例如 layer 裡其實就是它），這個連接不再需要
)

// stepDep 依某位玩家的行動判斷 rec 的一個連接是否兌現。played 是他打出/棄掉的牌（給提示時為 -1）。
// wait 為 true 時不套用 Finesse Urgency（self-finesse 要等其他解讀被排除，接收者暫時不打是正常的）。
func (s *state) stepDep(rec *clueRec, d dep, e game.Event, played int, wait bool) (dep, depStatus) {
	if d.player != e.Player {
		return d, depPending
	}
	if played == d.card {
		if e.Type == game.EvPlay && identOfCard(e.Card) == d.id {
			return d, depDone
		}
		if e.Type == game.EvPlay && !d.finesse {
			// prompt 打出的是別張（也成功）：承諾移到他下一張可能的被提示牌（由左而右）。筆記上沒有的話，再找提示資訊上
			// 可能是它的——筆記可能被別的提示的 prompt 寫成別張（自我對局 seed 1643：「2」prompt 他左邊的 1 當 r1，
			// 實際是 y1；之後 y4 prompt 右邊那張 1 當 y1、打出 r1，他就以為是 Hidden Finesse 而盲打）
			for _, ok := range []func(n *note) bool{
				func(n *note) bool { return n.poss.has(d.id) },
				func(n *note) bool { return !n.bad && n.explicit.has(d.id) },
			} {
				for _, id := range s.hands[d.player] {
					if n := s.notes[id]; id != played && n.clued && ok(n) {
						d.card = id
						if d.layers > 0 {
							d.layers-- // 照預期打出 layer（layeredPrompt）
							return d, depPeel
						}
						return d, depPending
					}
				}
			}
		}
		if n := s.notes[played]; d.finesse && n.clued && !n.explicit.has(d.id) {
			// 要盲打的牌後來被別的提示點到、提示資訊已排除它是那張：他是當成已提示的牌打出的，不是這個 finesse 的 layer
			// （自我對局 seed 2054：要他盲打的 finesse position 被紅色點到後打出 r3，他以為是 layer、再盲打下一張當 y2）
			return d, depFail
		}
		// Level 5：盲打出的是別張能打的牌 → Layered Finesse，他繼續盲打下一張；當成 prompt 打出的是別張能打的牌、
		// 又沒有其他可能的已提示牌 → Hidden Finesse，真正的牌在提示當下的 finesse position。兩者都在 layerSlot
		// 接收者自己的 Self-Finesse 沒有 layer：盲打出什麼，焦點就要對上它（原文 Bob is Lazy：「she knows that her previously unknown 2
		// that was the Finesse target must match」），其他要它是別張的解讀不成立
		// 例外（Layered Self-Finesse）：同色的前一張由別人盲打出來了，而沒有任何解讀要他打出的這張牌——不是在接焦點，是 layer，
		// 他繼續盲打（使用者回報 20261124-123604）
		selfFin := d.finesse && d.player == rec.target && !s.selfLayer(rec, d, identOfCard(e.Card))
		if e.Type == game.EvPlay && !selfFin && (d.finesse && s.knows(lvLayeredFinesse) && !s.dupLayer(rec, d.player, identOfCard(e.Card)) ||
			!d.finesse && s.knows(lvHiddenFinesse)) {
			if nc := s.layerSlot(rec, d.player, played, nil); nc >= 0 {
				st := depPending
				if d.layers > 0 {
					d.layers--
					st = depPeel
				}
				d.card, d.finesse = nc, true
				if !slices.Contains(rec.layered, d.player) {
					rec.layered = append(rec.layered, d.player)
				}
				return d, st
			}
		}
		return d, depFail
	}
	if s.knows(lvLayeredFinesse) && e.Type == game.EvPlay && identOfCard(e.Card) == d.id {
		return d, depGone // 他從別張牌打出了它（例如 Queued Finesse 中較早那張其實是 layer 裡的這張）
	}
	if !d.finesse || (wait || d.card == s.excused || s.deferred) && slices.Contains(s.hands[d.player], d.card) {
		return d, depPending
	}
	if !slices.Contains(s.hands[d.player], d.card) {
		return d, depFail
	}
	if n := s.notes[d.card]; n.clued {
		// 那張後來被直接提示了：提示資訊還容許它是那張，他就會當成已提示的牌照順序打，不必再急著盲打；
		// 不容許（例如要它是 y3，卻被點了藍色）就不是這個連接
		if n.explicit.has(d.id) {
			return d, depPending
		}
		return d, depFail
	}
	if s.knows(lvQueuedFinesse) && s.queuedBehind(d) {
		return d, depPending // Queued Finesse：他得先打完之前被 finesse 的牌（可能還在等前一張打出）
	}
	// finesse 要立刻盲打：牌已經可以打了，他卻做了別的事（不是去打另一張被 finesse 的牌）。
	// 但他自己的筆記還不確定那張現在能打（例如 self-finesse 可能是 b2 或 w2，b1 還沒打出）時，等是對的
	if s.playableNow(d.id) && !(played >= 0 && s.blindForOther(e, played)) {
		if n := s.notes[d.card]; n.finessed && !s.holderKnowsPlayable(d.card) {
			return d, depPending
		}
		if s.knows(lvHiddenFinesse) && e.Type == game.EvPlay && e.Player == d.player && played >= 0 {
			// Level 5 Hidden Finesse：他打出的是本來就知道能打、提示資訊上可能就是這張的已提示牌——從他的角度，那張就是
			// 已經有人會打的連接（alreadyGotten），他先打出它、發現不是才知道被 finesse，下一手才盲打，不算讓出
			// （使用者回報 20261201-100900：t5 使用者藍色點 AI-3 chop 上的 B2、要 finesse AI-1 的 B1，AI-1 先打出被「1」點到的 Y1、
			// t10 才盲打 B1；AI-2 以為他讓出了 finesse，把自己的 finesse position 當成 B1，被藍色點到的 B3 讀成 B1，
			// t15 還用「3」點了 AI-3 的另一張 B3）
			if p := s.notes[played]; p.clued && p.poss.has(d.id) && (p.willPlay || s.holderKnowsPlayable(played)) {
				return d, depPending
			}
		}
		if slices.Contains(rec.layered, d.player) && len(rec.cands) > 0 && !slices.ContainsFunc(rec.cands, func(c cand) bool {
			return !slices.ContainsFunc(c.deps, func(o dep) bool { return o.player == d.player && o.finesse })
		}) {
			// 他已經為這個提示盲打出 layer，而每種解讀都還要他接著盲打：大家都知道被 finesse 的是他，這次沒接著盲打
			// 只是延後（他該繼續盲打），不是在讓給別人（使用者回報 20261110-165310 t9：使用者盲打出 layer R1 後改給提示，
			// AI-1 以為「4」改成 self-finesse 自己而盲打錯 W5，AI-2 跟著盲打錯 B1）。有解讀已經被那次盲打完成時照舊——
			// 他不再盲打就證明是那個解讀（Level 5 Clandestine Finesse）
			return d, depPending
		}
		return d, depFail
	}
	return d, depPending
}

// selfLayer：接收者自己 self-finesse 的連接 d 盲打出了別張能打的牌 x，認得出 x 是 layer：這個解讀裡同色的前一張由別人盲打
// （provenColor；已經兌現的記在 rec.blindDone），而且這個提示沒有任何解讀（含 fallback）用得到 x 這個牌面（Bob is Lazy：有解讀要它時就是那個解讀）。
func (s *state) selfLayer(rec *clueRec, d dep, x ident) bool {
	if x.color() == d.id.color() {
		return false
	}
	all := append(slices.Clone(rec.cands), rec.fallback...)
	i := slices.IndexFunc(all, func(c cand) bool { return slices.Contains(c.deps, d) })
	if i < 0 || !s.provenColor(rec.target, d.id, all[i].deps) && !slices.ContainsFunc(rec.blindDone.list(), func(u ident) bool {
		return u.color() == d.id.color() && u.rank() < d.id.rank()
	}) {
		return false
	}
	return !slices.ContainsFunc(all, func(c cand) bool {
		return c.id == x || slices.ContainsFunc(c.deps, func(o dep) bool { return o.id == x })
	})
}

// blindForOther：他打的是已記成被 finesse 的別張牌——他是在接另一個 finesse，不是沒接這個。
// Level 5 起（finesse 可以排隊），盲打任何沒被提示的牌都算：他是在接他認為的某個 finesse。例如 Queued Finesse
// 照提示先後盲打：我收到的提示可能是直接的 w2、也可能是 finesse 他的 w2，我還沒記成被 finesse，他先盲打 w2
// 再打這個提示的 g1；或是我已經排除的 Double Finesse 的第二張。
func (s *state) blindForOther(e game.Event, played int) bool {
	n := s.notes[played]
	return n.finessed || s.knows(lvQueuedFinesse) && !n.clued && (e.Type == game.EvPlay || e.Type == game.EvMisplay)
}

// checkDeps 在每個行動「之前」呼叫，驗證所有待兌現的 prompt / finesse。
func (s *state) checkDeps(e game.Event, played int) {
	// 這張牌已能由我看得到的某個提示解釋（它在那次提示的連接計畫中），
	// 就不能拿來當作其他提示的證據
	explained := map[*clueRec]bool{}
	for _, rec := range s.recs {
		for _, d := range rec.plan {
			if d.card == played {
				explained[rec] = true
			}
		}
	}
	if s.posResp || played >= 0 && (s.gdCard(played) || played == s.bluffCard) {
		// Level 8：回應 Positional Discard / Misplay 的盲打；Level 10：Gentleman's Discard 的盲打；Level 11：Bluff 的盲打
		explained[nil] = true
	}
	// Level 5：有提示的解讀正好要他盲打出這張牌面時，其他提示不能把這次盲打當成 layer（Layered Finesse）的證據——
	// 那是比較牽強的解讀（自我對局 seed 491：黃色要 Cathy 盲打 y1，之後的「2」也有「w2，Cathy 的 y1 是 layer」的解讀，
	// 她盲打出 y1，接收者把兩個提示都當成證明了，「2」就被縮成 w2，實際是 b2）
	exactFor := map[*clueRec]bool{}
	if s.knows(lvLayeredFinesse) && e.Type == game.EvPlay && played >= 0 {
		for _, rec := range s.recs {
			if slices.ContainsFunc(append(slices.Clone(rec.cands), rec.fallback...), func(c cand) bool {
				return slices.ContainsFunc(c.deps, func(d dep) bool {
					return d.player == e.Player && d.finesse && d.card == played && d.id == identOfCard(e.Card)
				})
			}) {
				exactFor[rec] = true
			}
		}
	}
	layerOnly := func(rec *clueRec, peeled idSet, done int) bool {
		return done < 0 && peeled != 0 && !exactFor[rec] && len(exactFor) > 0
	}
	// Level 5 Queued Finesse：盲打照提示的先後兌現。最早一個有解讀要他盲打這張牌的提示擁有他這次的盲打
	// （打出的不是預期的牌面就是 layer），之後的提示先不拿它當證據，等他下一手（自我對局 seed 1226：紅色可能是
	// r2、要 Bob finesse r1，他的 finesse position 是 layer y1；我把他盲打出的 y1 當成之後的「2」是 y2 的證明、
	// 丟掉了 save 的解讀，chop 上的 w2 就被打錯）
	var claim *clueRec
	if s.knows(lvLayeredFinesse) && e.Type == game.EvPlay && played >= 0 && !s.notes[played].clued {
		for _, rec := range s.recs {
			if slices.ContainsFunc(rec.cands, func(c cand) bool {
				return slices.ContainsFunc(c.deps, func(d dep) bool { return d.player == e.Player && d.finesse && d.card == played })
			}) && (claim == nil || rec.seq < claim.seq) {
				claim = rec
			}
		}
	}
	otherExplains := func(rec *clueRec) bool {
		for r := range explained {
			if r != rec {
				return true
			}
		}
		return claim != nil && claim != rec && claim.seq < rec.seq
	}
	proved := s.blindProves(e, played, explained)
	for _, rec := range s.recs {
		// 接收者角度的解讀
		passedBefore := slices.Clone(rec.cands)
		depsBefore := append(depsOf(rec.cands), depsOf(rec.fallback)...)
		kept, changed, done, peeled := s.stepCands(rec, rec.cands, e, played, -1)
		// 沒盲打的人是我自己也一樣（我看不到自己的 finesse position，接收者角度的解讀裡有要我盲打的；我沒打，
		// 大家就會補回其他解讀，例如接收者自己的 Self-Finesse——使用者回報 20261022-123841：「2」要 AI-2 Self-Finesse w1，
		// AI-1 以前只記了「finesse 我」的解讀，沒打之後解讀全被刪光，一直不知道那張是 w2，t8 又白白提示它）
		if s.knows(lvSelfFinesse) && e.Player != rec.target && !slices.Contains(rec.passed, e.Player) {
			kept = s.retryFinesse(rec, e, played, passedBefore, kept)
		}
		// 可能是 save clue 的提示不會觸發 prompt，已提示的連接牌被打出證明不了什麼；
		// 但 finesse 的盲打不同：save clue 不會讓人盲打，沒有別的提示能解釋的盲打就證明是 play clue
		// Level 5：照預期盲打出 layer（peeled）也證明是 finesse，同樣只留需要它的解讀
		mayBeSave := slices.ContainsFunc(kept, func(c cand) bool { return c.save })
		blind := peeled != 0 || done >= 0 && slices.ContainsFunc(rec.cands, func(c cand) bool {
			return slices.ContainsFunc(c.deps, func(d dep) bool { return d.card == done && d.finesse })
		})
		// Level 5：要盲打的牌後來被別的提示點到才打出，不是照這個提示盲打的，不能當證據
		// （例如 Layered Finesse 的真正那張被直接提示，接收者不該因此以為是那個解讀）。
		// 看「被提示點到」的時間，不是「被拿到」的時間：看得到焦點的人早就把它記成被這個提示 finesse，
		// 只有他們把打出當成證據，筆記就不一致（使用者回報 20261102-165637：AI-2 的紅色要 Reverse Finesse AI-1 的 M2，
		// 使用者接著用「2」點到它，AI-1 打出後只有 AI-2 認定使用者知道紅牌是 M3，把使用者點到 Y1 的黃色讀成「M5，
		// 使用者的 M3、prompt AI-1 的 M4」而不打 Y1）
		clued := s.knows(lvLayeredFinesse) && played >= 0 && s.notes[played].clued &&
			!slices.Contains(rec.fresh, played) && s.notes[played].cluedAt > rec.seq
		if hit := done >= 0 || peeled != 0; hit && (mayBeSave && !blind || otherExplains(rec) && !explained[rec] || clued || layerOnly(rec, peeled, done)) {
			// 別的提示已解釋這次打出：不排除，只把這個連接視為已完成
			if done >= 0 {
				kept = dropDep(kept, done)
			}
		} else if hit {
			kept, changed = onlyWith(kept, done, peeled), true
		}
		var freed []dep
		if rec == proved {
			kept, freed = provedBy(kept, identOfCard(e.Card))
			changed = true
		}
		// 還沒輪到的 self-prompt / self-finesse 解讀也照樣追蹤；接收者自己的 finesse 不必急著打
		fb, _, fdone, fpeeled := s.stepCands(rec, rec.fallback, e, played, rec.target)
		if fdone >= 0 {
			fb = onlyWith(fb, fdone, fpeeled)
		}
		if rec == proved {
			var ffreed []dep
			fb, ffreed = provedBy(fb, identOfCard(e.Card))
			freed = append(freed, ffreed...)
			// 被拿掉的 prompt 那張牌可能是後面某張的連接牌（Prompts > Finesses），煙火更新後重找（afterPlay）
			rec.reconnect = true
		}
		rec.cands, rec.fallback = kept, fb
		for _, d := range freed {
			// 這個提示寫在那張已提示牌上的推論（「y2 或 m2」）全部作廢
			if s.holder(d.card) >= 0 && slices.Contains(rec.changed, d.card) && !s.notes[d.card].finessed {
				s.resetNote(d.card)
			}
		}
		promoted := false
		// 被盲打證明的提示等煙火更新後重找連接時再升格（reconnectCands），免得照舊的連接寫筆記
		if len(rec.cands) == 0 && len(rec.fallback) > 0 && rec != proved {
			// 其他解讀都不成立了：輪到 self-prompt / self-finesse（Level 2 The Self-Finesse）
			rec.cands, rec.fallback = rec.fallback, nil
			changed, promoted = true, true
		}
		if changed {
			s.refreshFocus(rec)
		}
		if promoted {
			s.promoteFocus(rec)
			s.selfMark(rec, rec.target)
		}
		if changed && rec.target == s.me {
			s.markCommon(rec)
		}
		// Level 5：我自己的 layer 盲打出別張牌後，下一張就是（每種解讀都一樣時）
		if rec.target == s.me && e.Player == s.me && played >= 0 && s.knows(lvLayeredFinesse) && s.notes[played].finessed {
			s.selfMark(rec, s.me)
		}

		// 我自己推論出的連接
		var plan []dep
		stale, selfLayerFail, finDiscarded := false, false, false
		for _, d := range rec.plan {
			// 別人打出了我計畫要某人打的牌面（例如我以為自己被提示的黃牌是 y2，卻是別人盲打出 y2）：計畫要重算
			if e.Type == game.EvPlay && e.Player != d.player && identOfCard(e.Card) == d.id {
				stale = true
			}
			nd, st := s.stepDep(rec, d, e, played, false)
			switch st {
			case depFail:
				s.resetNote(d.card)
				if d.player == rec.target && d.finesse && d.layers > 0 && e.Player == d.player && played != d.card {
					selfLayerFail = true
				}
				if d.finesse && e.Type == game.EvDiscard && played == d.card {
					finDiscarded = true
				}
			case depGone:
				s.release(rec, d)
			case depPending, depPeel:
				plan = append(plan, nd)
			}
		}
		old := slices.Clone(rec.plan)
		s.shiftLayered(rec, plan, e.Player, played)
		for _, nd := range plan {
			if !slices.ContainsFunc(old, func(d dep) bool { return d.card == nd.card && d.id == nd.id }) {
				s.markDep(rec, nd)
			}
		}
		rec.plan = plan
		s.dropOrphanDeps(rec, depsBefore, played)
		if rec.promptWait > 0 && rec.promptWait-1 == e.Player && e.Type != game.EvDraw && !s.deferred {
			// 我之後那位看得到我的已提示牌：他沒盲打出那張，就是看到我這張正是它，prompt 的是我（deferMyPrompt）；
			// 他盲打出了，計畫照新的煙火重算（stale）。他這手是可以延後盲打的緊急行動（Urgency Principle 的例外、
			// 餵提示給鎖手的人，s.deferred）時不算，再等他一回合（使用者回報 20261118-095623：使用者綠色點 AI-1 的 G4，
			// AI-3 的 finesse position 是 G2，t36 AI-3 先救使用者 chop 上的 Y4、晚一手再盲打，AI-2 以為 prompt 的是自己
			// 被綠色點過的 G3、當成 G2 打錯）
			rec.promptWait = 0
			if !stale {
				for _, d := range rec.plan {
					if d.player == s.me {
						s.markDep(rec, d)
					}
				}
			}
		}
		rec.stale = rec.stale || stale // 煙火更新後（afterPlay）才重算
		// 我計畫要盲打的牌被持有者棄掉了（他不是被 finesse 的人）：牌離手後（afterPlay）照現在的手牌重找連接，多半落在
		// 我自己的 finesse position（使用者回報 20261201-122217：使用者「3」點 AI-1 的 B3，AI-1 的 finesse position 是 B1、
		// AI-3 的也是 B1，AI-3 照「看得到的 finesse position 優先」當成 AI-1 的 Self-Finesse；t42 AI-1 棄掉那張 B1，
		// AI-3 的計畫只剩 prompt AI-2 的 B2，t44 不盲打而棄牌）
		rec.stale = rec.stale || finDiscarded && !selfLayerFail
		if selfLayerFail && !stale {
			// 接收者輪到了卻沒盲打我以為的 Layered Self-Finesse：不是他，照原本的找法重算（多半是我自己的 finesse position）
			rec.noSelfLayer = true
			s.replan(rec)
		}
	}
}

// blindProves：有人盲打出一張沒被提示、我也沒記成被 finesse、沒有任何計畫解釋的牌 t——它是某個提示的 finesse。
// 只有一個提示的某些解讀要 t、卻是靠別人（例如接收者自己）的已提示牌 prompt 出來時，就是那個提示：給提示者看得到
// 那張已提示牌不是 t，所以改用 finesse（使用者回報 20261016-181213：AI-2 以為「3」是 self-prompt 自己黃色的牌當 y2 / m2，
// AI-1 盲打出 m2 就證明是 m3，那張黃色的牌和這個提示無關；以前仍記成「y2 或 m2」，之後被縮成 m2 當垃圾棄掉）。
func (s *state) blindProves(e game.Event, played int, explained map[*clueRec]bool) *clueRec {
	if e.Type != game.EvPlay || played < 0 {
		return nil
	}
	n := s.notes[played]
	if n.clued {
		return nil
	}
	t := identOfCard(e.Card)
	var found *clueRec
	for _, rec := range s.recs {
		if rec.seq <= s.notes[played].drawn {
			continue
		}
		// 接收者自己的 self-prompt 解讀在還有其他解讀時放在 fallback，也算（例如給提示者看不到自己的牌，以為接收者
		// 可能讀成 finesse 自己；使用者回報 20261110-101232：AI-2 以為 AI-3 可能把「4」讀成「W4，finesse AI-2 的 W2、W3」，
		// G4 那條在 fallback）
		// 可能是 save clue 的提示（有 save 解讀）不會讓人盲打：fallback 只在所有解讀都失敗後才升格，save 解讀不會失敗，
		// fallback 裡要他盲打這張的解讀就不是他盲打的理由（使用者回報 20261120-144720：AI-2 的「5」救 AI-1 chop 上的 W5，
		// fallback 留著「W5，AI-1 Self-Finesse W2–W4」；使用者的白色點 AI-3 的 W4、finesse AI-1 的 W2，AI-1 盲打出 W2 後
		// AI-2 以為可能是照那個 fallback，不當成證明，一直不知道自己被白色點過的牌是要被 prompt 的 W3）
		saveRec := slices.ContainsFunc(rec.cands, func(c cand) bool { return c.save })
		for i, c := range append(slices.Clone(rec.cands), rec.fallback...) {
			if (i < len(rec.cands) || !saveRec) && slices.ContainsFunc(c.deps, func(d dep) bool { return d.card == played }) {
				return nil // 這個提示本來就要他盲打這張，照一般流程處理
			}
			if slices.ContainsFunc(c.deps, func(d dep) bool { return d.id == t && !d.finesse && d.player != e.Player }) {
				if found != nil && found != rec {
					return nil // 不只一個提示可能，分不出是哪個
				}
				found = rec
			}
		}
	}
	// 我記成被別的提示 finesse 的牌不算（我自己替同一個提示算的計畫寫的 finesse 不擋）
	if n.finessed && n.finRec != found {
		return nil
	}
	// 別的提示（或 Positional / Gentleman's Discard、Bluff）能解釋這次盲打時不算；我自己替同一個提示算的計畫正好要它
	// （我看得到焦點），照樣證明接收者角度的解讀
	for r := range explained {
		if r != found {
			return nil
		}
	}
	return found
}

// provedBy：t 已由別人盲打出來，只留需要 t 的解讀，並拿掉靠已提示牌 prompt 出 t 的那個連接（回傳它們，筆記要作廢）。
func provedBy(cs []cand, t ident) (kept []cand, freed []dep) {
	for _, c := range cs {
		i := slices.IndexFunc(c.deps, func(d dep) bool { return d.id == t })
		if i < 0 {
			continue
		}
		freed = append(freed, c.deps[i])
		c.deps = slices.Delete(slices.Clone(c.deps), i, i+1)
		kept = append(kept, c)
	}
	return kept, freed
}

// replan：照現在的煙火重新找我看得到的焦點需要的連接：先撤掉舊計畫寫下的筆記，再照新計畫寫
// （例如 Bob 盲打出 y2，證明給提示者用的是他的 finesse，我被提示的黃牌就是 y3 的 prompt，不是 y2）。
func (s *state) replan(rec *clueRec) {
	t, ok := s.see(s.me, rec.focus)
	if !ok || s.holder(rec.focus) < 0 || s.trash(t) {
		return
	}
	for _, d := range rec.plan {
		if s.holder(d.card) >= 0 && slices.Contains(rec.changed, d.card) {
			if n := s.notes[d.card]; n.finRec == rec || !n.finessed {
				s.resetNote(d.card)
			}
		}
	}
	deps, ok := s.connectRec(rec, s.me, t)
	if !ok {
		rec.plan = nil
		return
	}
	if !slices.ContainsFunc(rec.cands, func(c cand) bool { return c.id == t }) {
		deps = slices.DeleteFunc(deps, func(d dep) bool { return d.player == rec.target })
	}
	for _, d := range deps {
		s.markDep(rec, d)
	}
	rec.plan = deps
}

// focusDiscarded：某個提示的焦點被持有者棄掉了——他知道那張沒用（例如被 Fix Clue 修正後的重複牌，或 Sarcastic
// Discard），那個提示就不是要人打牌的 play clue，為它寫下的 prompt / finesse 筆記全部作廢（使用者回報
// 20261015-173634：綠色修正了使用者重複的 g2，AI-1 卻當成 tempo clue、以為自己要 Reverse Finesse g1；
// 使用者接著棄掉 g2，AI-1 仍照舊盲打而打錯）。
func (s *state) focusDiscarded(card int) {
	for _, rec := range s.recs {
		if rec.focus != card {
			continue
		}
		for _, ds := range append([][]dep{rec.plan}, append(depsOf(rec.cands), depsOf(rec.fallback)...)...) {
			for _, d := range ds {
				if d.card != card && s.holder(d.card) >= 0 && slices.Contains(rec.changed, d.card) {
					if n := s.notes[d.card]; n.finRec == rec || !n.finessed && n.poss == setOf(d.id) {
						s.resetNote(d.card)
					}
				}
			}
		}
		rec.plan, rec.cands, rec.fallback = nil, nil, nil
	}
}

// focusPlayed：某個提示的焦點成功打出了，這個提示就結束了：剩下的解讀（多半是靠我自己看不到的牌、從接收者角度
// 猜的 finesse，或還沒升格的 self-finesse）都不成立，為它們寫下的筆記作廢。以前留著，之後那些解讀失敗時 fallback
// 被升格，把接收者的牌記成被 finesse（使用者回報 20261118-151216：t7「4」點使用者的 G4，AI-3 盲打 G2、AI-2 打出 G3、
// 使用者 t13 打出 G4，AI-3 的紀錄仍留著「R4 / Y4 / W4，finesse 我」與「G4，使用者 Self-Finesse G3」，t15 升格後把
// 使用者 slot 4 的 B1 記成被 finesse，t24 用「1」把它當成會打錯的牌來修）。
func (s *state) focusPlayed(card int) {
	for _, rec := range s.recs {
		if rec.focus != card {
			continue
		}
		for _, ds := range append(depsOf(rec.cands), depsOf(rec.fallback)...) {
			for _, d := range ds {
				if d.card != card && s.holder(d.card) >= 0 && slices.Contains(rec.changed, d.card) &&
					!slices.ContainsFunc(rec.plan, func(p dep) bool { return p.card == d.card }) {
					if n := s.notes[d.card]; n.finRec == rec || !n.finessed && n.poss == setOf(d.id) {
						s.resetNote(d.card)
					}
				}
			}
		}
		rec.cands, rec.fallback = nil, nil
	}
}

// dropOrphanDeps：這次行動讓 rec 剩下的解讀全部不成立（cands、fallback 都空了），這個提示就結束了：和焦點打出
// （focusPlayed）一樣，為那些解讀寫下、計畫也沒在用的連接筆記（被 finesse / prompt 成某張）作廢。以前留著
// （使用者回報 20261118-151216：AI-3 替使用者猜的「G4，使用者 Self-Finesse G3」在 t9 使用者給提示時就不成立了，
// 使用者 slot 4 的 B1 卻一直記成被 finesse；以前把 t9 的提示當成延後盲打才沒露出來）。
// 只丟掉部分解讀時不動：一張牌常被好幾種解讀記成不同牌面（例如 finesse 的 R1 / Y1 / W2），筆記照剩下的解讀收斂。
// 這次被打出 / 棄掉的牌（played）不動：之後的推論（Gentleman's / Sarcastic Discard 等）要看它被記成什麼。
func (s *state) dropOrphanDeps(rec *clueRec, before [][]dep, played int) {
	if len(rec.cands) > 0 || len(rec.fallback) > 0 {
		return
	}
	used := func(card int) bool {
		for _, ds := range append([][]dep{rec.plan}, append(depsOf(rec.cands), depsOf(rec.fallback)...)...) {
			if slices.ContainsFunc(ds, func(d dep) bool { return d.card == card }) {
				return true
			}
		}
		return false
	}
	for _, ds := range before {
		for _, d := range ds {
			if d.card == rec.focus || d.card == played || s.holder(d.card) < 0 || !slices.Contains(rec.changed, d.card) || used(d.card) {
				continue
			}
			if n := s.notes[d.card]; n.finessed && n.finRec == rec || !n.finessed && n.poss == setOf(d.id) {
				s.resetNote(d.card)
			}
		}
	}
}

// release：rec 要的牌已經由別張打出，原本為它寫下的筆記（被 finesse / prompt 成那張）作廢——
// 但這個提示的其他解讀還要這張牌（當成別的牌面）時不動。
func (s *state) release(rec *clueRec, d dep) {
	if s.holder(d.card) < 0 || !slices.Contains(rec.changed, d.card) {
		return
	}
	other := func(o dep) bool { return o.card == d.card && o.id != d.id }
	for _, ds := range append([][]dep{rec.plan}, append(depsOf(rec.cands), depsOf(rec.fallback)...)...) {
		if slices.ContainsFunc(ds, other) {
			return
		}
	}
	if n := s.notes[d.card]; n.finRec == rec || !n.finessed && n.poss == setOf(d.id) {
		s.resetNote(d.card)
	}
}

// stepCands 依這次行動推進每種解讀的連接，丟掉連接失敗的解讀。done 是剛兌現的連接牌（沒有則 -1）；
// peeled 是照預期盲打出 layer 的解讀（Level 5，它們也算「需要這次打出的牌」）。
// waitFor 這位玩家的 finesse 不套用 Finesse Urgency。
// promptPassed（Level 2）：接收者角度的解讀 c 要某人（不是接收者自己）打出他已提示的牌當 prompt，那張現在就能打，
// 他輪到了卻棄牌——prompt 的解讀不成立。原文 Self-Finesse：「If the clue looks like it could be a Prompt, then the
// clue receiver will not play anything and assume that it is a Prompt. (At least, until the other player has had a chance to
// play the Prompted card.)」；Level 5 Schrödinger's Cat：「they will often have to wait for everyone else to have a turn to allow
// for the possibility of a Prompt」。使用者指正 20261022-145748 t8：「3」點到 AI-2 的 w3，AI-2 也可能讀成 y3（prompt 使用者的
// 黃牌當 y2），使用者沒打黃牌就確定是 w3；以前 prompt 永遠可以等，AI-1 以為 AI-2 會一直卡著而改做 5 Stall。
// 他給提示時再等一回合：可能在做緊急的事（救 chop、給快被棄的牌 play clue……）。試過給提示也算沒打，Lv2 5 人局 500 局
// -0.13、打錯變多——AI 被 prompt 時常先救人或給 finesse；只算棄牌時各等級持平。Scream / Shout Discard 也是緊急的事。
func (s *state) promptPassed(rec *clueRec, c cand, e game.Event, played, waitFor int) bool {
	if !s.knows(lvSelfFinesse) || e.Type != game.EvDiscard || s.detectScream(e.Player, e.Card.ID) != nil {
		return false
	}
	return slices.ContainsFunc(c.deps, func(d dep) bool {
		return !d.finesse && d.player == e.Player && d.player != rec.target && d.player != waitFor &&
			s.playableNow(d.id) && slices.Contains(s.hands[d.player], d.card) && !s.mayDeferPrompt(rec, d)
	})
}

// mayDeferPrompt：被 prompt 的 d.player 之後（給提示者再輪到之前）有另一位（不是接收者）的 finesse position 可能正好是 d.id——
// 我看得到就是它，或那是我自己而我的筆記容許。他看不到自己的已提示牌，照 deferMyPrompt 會先等那人盲打，這次沒打不算沒接 prompt
// （否則只有他一個人知道還在等，其他人照 promptPassed 刪掉這個解讀，筆記就不一致）。
func (s *state) mayDeferPrompt(rec *clueRec, d dep) bool {
	if !s.knows(lvReverseFinesse) || d.player == rec.giver || rec.free.prompts(s.notes[d.card]) {
		return false
	}
	pos := func(p int) int { return (p - rec.giver + s.n) % s.n }
	for q := range s.n {
		// 他提示之後已經行動過：d.player 只等他一回合（deferMyPrompt 的 promptWait），之後就不再等
		if q == d.player || q == rec.giver || pos(q) <= pos(d.player) || s.acted[q] > rec.seq {
			continue
		}
		fp := s.finesseSlot(q, nil)
		if fp < 0 {
			continue
		}
		if u, ok := s.see(s.me, fp); ok && u == d.id || !ok && s.notes[fp].poss.has(d.id) {
			return true
		}
	}
	return false
}

func (s *state) stepCands(rec *clueRec, cs []cand, e game.Event, played, waitFor int) (kept []cand, changed bool, done int, peeled idSet) {
	done = -1
	for _, c := range cs {
		fail, gone := false, false
		c.deps = slices.Clone(c.deps)
		for i, d := range c.deps {
			nd, st := s.stepDep(rec, d, e, played, d.player == waitFor)
			switch st {
			case depFail:
				fail = true
			case depDone:
				done = d.card
				if d.finesse && d.player != rec.target {
					rec.blindDone |= setOf(d.id)
				}
			case depPeel:
				peeled |= setOf(c.id)
			case depGone:
				gone = true
				s.release(rec, d)
			}
			c.deps[i] = nd
		}
		s.shiftLayered(rec, c.deps, e.Player, played)
		if !fail && s.promptPassed(rec, c, e, played, waitFor) {
			fail = true
		}
		if fail {
			changed = true
			continue
		}
		if gone {
			c.deps = slices.DeleteFunc(slices.Clone(c.deps), func(d dep) bool {
				return e.Type == game.EvPlay && d.player == e.Player && d.card != played && identOfCard(e.Card) == d.id
			})
		}
		kept = append(kept, c)
	}
	return kept, changed, done, peeled
}

// shiftLayered：同一人在同一串連接裡的 finesse 要落在不同的牌上。打出 layer 後前一個連接移到他下一張被這個提示
// finesse 的牌（layerSlot），後面的就依序再往右移一張（使用者回報 20261103-122248：AI-1 被 finesse y1、y2、y3，
// finesse position 是 layer w1；以前 y1 的承諾跳過已記成 y2 的 slot 2、落在 slot 3，就把 y2 當 y1 盲打）。
func (s *state) shiftLayered(rec *clueRec, deps []dep, p, played int) {
	var used []int
	for i, d := range deps {
		if d.player != p {
			continue
		}
		if d.finesse && slices.Contains(used, d.card) {
			if nc := s.layerSlot(rec, p, played, used); nc >= 0 {
				deps[i].card = nc
			}
		}
		used = append(used, deps[i].card)
	}
}

// onlyWith：有人照這個提示打出了連接牌 card，只保留需要那張牌的解讀（並把它視為已完成）；
// peeled 裡的解讀是照預期盲打出 layer，也保留。
func onlyWith(cs []cand, card int, peeled idSet) []cand {
	var only []cand
	for _, c := range cs {
		if i := slices.IndexFunc(c.deps, func(d dep) bool { return d.card == card }); i >= 0 {
			c.deps = slices.Delete(slices.Clone(c.deps), i, i+1)
			only = append(only, c)
		} else if !c.save && peeled.has(c.id) {
			only = append(only, c)
		}
	}
	return only
}

// dropDep 把連接牌 card 視為已完成（不排除任何解讀）。
func dropDep(cs []cand, card int) []cand {
	for i := range cs {
		cs[i].deps = slices.DeleteFunc(slices.Clone(cs[i].deps), func(d dep) bool { return d.card == card })
	}
	return cs
}

func depsOf(cs []cand) [][]dep {
	var out [][]dep
	for _, c := range cs {
		out = append(out, c.deps)
	}
	return out
}

// recheckDelayed：delayed play clue 的解讀是靠「已經有人會打的牌」接上的。那些牌打出或棄掉後，
// 若證實不是需要的牌（例如以為可能是 g1 的 1 打出來是 y1），這個解讀就不成立了，從筆記移除。
// 但那張牌在提示當時就在別人（不是給提示者）手上時，給提示者早就看得到它不是：他要的若是這個牌面，就是要人 finesse
// 那張缺的牌——看得到焦點的人照現在的煙火替實際牌面重找連接（connectRec），找得到就改成那個解讀（要接收者自己盲打的
// 放進 fallback）。接收者看不到焦點，照舊。
// 使用者回報 20261120-170125：t1 紅色點到 AI-1 的 M1（大家記成「R1 或 M1」），t5 使用者「2」點 AI-1 的 R2、要 Reverse
// Finesse AI-3 的 R1；t6 打出的是 M1 後「R2」的解讀被拿掉，大家只剩 M2，AI-3 不盲打，AI-2 只好在 t7 重複點「2」。
func (s *state) recheckDelayed(e game.Event) {
	for _, rec := range s.recs {
		if s.holder(rec.focus) < 0 || rec.bluff {
			continue // Bluff 的焦點本來就差一張（沒有人會打的那張），不是靠已經會打的牌接上的
		}
		seen := e.Type == game.EvPlay && e.Player != rec.giver && s.notes[e.Card.ID] != nil && s.notes[e.Card.ID].drawn < rec.seq
		var moved []cand
		kept := slices.DeleteFunc(slices.Clone(rec.cands), func(c cand) bool {
			if c.save || len(c.deps) > 0 || s.trash(c.id) || s.playableNow(c.id) {
				return false
			}
			deps, ok := s.connectRec(rec, rec.target, c.id)
			// 給提示者的意思只有一個：只有看得到焦點的人、而且只為實際的牌面這樣改（其他被推翻的牌面不是他要的，
			// 改成 finesse 會讓看不到自己手牌的人跟著盲打錯）
			// 實際牌面還有 save 的解讀時，給提示者的意思是救它，不是 finesse
			saved := slices.ContainsFunc(rec.cands, func(o cand) bool { return o.id == c.id && o.save })
			if x, vis := s.see(s.me, rec.focus); ok && len(deps) > 0 && seen && vis && x == c.id && !saved {
				moved = append(moved, cand{id: c.id, deps: deps})
			}
			return !ok || len(deps) > 0
		})
		if len(kept) > 0 && len(kept) < len(rec.cands) {
			for _, c := range moved {
				if slices.ContainsFunc(c.deps, func(d dep) bool { return d.player == rec.target }) {
					rec.fallback = append(rec.fallback, c)
				} else {
					kept = append(kept, c)
				}
			}
			rec.cands = kept
			s.refreshFocus(rec)
			if len(moved) > 0 {
				s.replan(rec) // 我看得到焦點時，計畫也照新的煙火重算
			}
		}
	}
}

// refutePrompts：R 剛收到的提示資訊推翻了之前某個解讀要 R 的已提示牌當 prompt 打出的牌面（例如以為被 prompt 的 2 是 W2，
// 之後被黃色點到）——那個連接不成立，照提示當下的手牌重新找（connectRec；Prompts > Finesses 的下一個選擇，多半是 finesse），
// 找不到就丟掉那個解讀；我的計畫也重算（使用者回報 20261104-145826：使用者「3」點 AI-1 的 W3，AI-2 以為是 prompt 自己被救下的 2
// 當 W2，t8 AI-1 的黃色揭露那張是 Y2 後仍照舊，不知道 AI-1 的 finesse position 已被 finesse，t9 又給了一個要 finesse 它的提示）。
// reconnectCands：照現在的煙火重找接收者角度每個解讀還缺的連接（提示當下的手牌，connectRec），找不到就丟掉那個解讀。
// 用在盲打證明了某個提示之後（blindProves）：被拿掉的 prompt 那張已提示牌可能就是下一張的連接牌——例如「4」的解讀原本是
// 「self-prompt 綠牌當 G2、self-finesse G3」，別人盲打出 G2 後，綠牌照 Prompts > Finesses 是 G3 的 prompt，不是 self-finesse
// （使用者回報 20261110-101232）。
func (s *state) reconnectCands(rec *clueRec) {
	if s.holder(rec.focus) < 0 {
		return
	}
	redo := func(cs []cand) []cand {
		var out []cand
		for _, c := range cs {
			if c.save || len(c.deps) == 0 {
				out = append(out, c)
				continue
			}
			if deps, ok := s.connectRec(rec, rec.target, c.id); ok {
				c.deps = deps
				out = append(out, c)
			}
		}
		return out
	}
	rec.cands, rec.fallback = redo(rec.cands), redo(rec.fallback)
	promoted := false
	if len(rec.cands) == 0 && len(rec.fallback) > 0 {
		rec.cands, rec.fallback = rec.fallback, nil
		promoted = true
	}
	s.refreshFocus(rec)
	if promoted {
		s.promoteFocus(rec)
		s.selfMark(rec, rec.target)
	}
	if rec.target == s.me {
		s.markCommon(rec)
	}
}

func (s *state) refutePrompts(R int) {
	refuted := func(d dep) bool {
		return !d.finesse && s.holder(d.card) == R && !s.notes[d.card].explicit.has(d.id)
	}
	for _, rec := range s.recs {
		if s.holder(rec.focus) < 0 {
			continue
		}
		changed := false
		redo := func(cs []cand) []cand {
			var out []cand
			for _, c := range cs {
				if !slices.ContainsFunc(c.deps, refuted) {
					out = append(out, c)
					continue
				}
				changed = true
				if deps, ok := s.connectRec(rec, rec.target, c.id); ok {
					c.deps = deps
					out = append(out, c)
				}
			}
			return out
		}
		rec.cands, rec.fallback = redo(rec.cands), redo(rec.fallback)
		promoted := false
		if len(rec.cands) == 0 && len(rec.fallback) > 0 {
			rec.cands, rec.fallback = rec.fallback, nil
			changed, promoted = true, true
		}
		if changed {
			s.refreshFocus(rec)
		}
		if promoted {
			s.promoteFocus(rec)
			s.selfMark(rec, rec.target)
		}
		if changed && rec.target == s.me {
			s.markCommon(rec)
		}
		if slices.ContainsFunc(rec.plan, refuted) {
			s.replan(rec)
		}
	}
}

// afterPlay 重新檢查還在追蹤的提示，並丟掉已經沒有東西要追蹤的紀錄。
func (s *state) afterPlay(e game.Event) {
	for _, rec := range s.recs {
		if rec.reconnect {
			rec.reconnect = false
			s.reconnectCands(rec)
			// 我看得到焦點時，我自己的計畫也照新的煙火重算：提示當下可能根本排不出計畫（例如以為要 prompt 我自己的已提示牌
			// 當下一張，再下一張卻沒人有），盲打證明了是 finesse 之後，我那張就是下一張的 prompt（使用者回報 20261120-144720）
			rec.stale = true
		}
		if rec.stale {
			rec.stale = false
			s.replan(rec)
		}
	}
	s.recheckDelayed(e)
	s.recs = slices.DeleteFunc(s.recs, func(r *clueRec) bool {
		if len(r.plan) > 0 || s.holder(r.focus) >= 0 {
			return false
		}
		for _, c := range r.cands {
			if len(c.deps) > 0 {
				return false
			}
		}
		return true
	})
}

// dupLayer：盲打出的 x 不可能是 Layered Finesse 的 layer——提示當時別人（不是盲打的人、也不是給提示者）手上已經有被提示、
// 就是 x 的牌：給提示者看得到它，layer 先打出那張就成了重複，他不會這樣給（原文 Level 5 給 Layered Finesse 的前提；
// AI 自己給時也避開，gottenElsewhere）。使用者回報 20261112-142830：AI-3 以為藍色是 Reverse Finesse 自己的 B2，盲打出 Y2，
// AI-1 被黃色點到的 Y2 早在藍色之前就被提示了，AI-3 卻當成 layer、接著把下一張 G4 當 B2 盲打錯。
func (s *state) dupLayer(rec *clueRec, blind int, x ident) bool {
	for q := range s.n {
		if q == blind || q == rec.giver {
			continue
		}
		for _, id := range s.hands[q] {
			n := s.notes[id]
			if !n.clued || n.cluedAt >= rec.seq || n.bad {
				continue
			}
			if t, ok := s.see(s.me, id); ok && t == x || !ok && n.poss == setOf(x) {
				return true
			}
		}
	}
	return false
}
