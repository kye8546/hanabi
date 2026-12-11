package hgroup

import (
	"slices"

	"hanabi/game"
)

// note 是一張手牌的「卡片筆記」（H-Group 要求每個人替每張牌做筆記）。
type note struct {
	clued    bool     // 曾被提示點到
	finessed bool     // 沒被點到但已被承諾要盲打（finesse），視同隱形提示
	finRec   *clueRec // finesse 這張牌的那次提示（knowsFinessed 用）
	willPlay bool     // 是 play clue 的焦點（或被 prompt / finesse），持有者遲早會打
	vouched  bool     // 別人的提示點到同一人兩張一樣的牌：給提示者判斷持有者分得出哪張是重複的（vouchDuplicates）
	giver    int      // 第一次「拿到」這張牌（提示或 finesse）的給提示者；-1 = 還沒被拿到
	seq      int      // 第一次被拿到時的事件序號
	cluedAt  int      // 第一次被提示點到時的事件序號（先被 finesse、後來才被提示時和 seq 不同）
	start    bool     // 起手牌（Level 3 Playing Multiple 1's：起手牌的 1 由舊到新打）
	bad      bool     // 已知是沒用的牌（Level 3 Fix Clue、多出來的 1），不論筆記上還剩哪些牌面
	cm       bool     // Level 4 Chop Moved：沒被提示，但視同有隱形提示、永遠不棄（chop 跳過它）；被提示點到後就是一般的已提示牌
	// layerAlt：被 prompt 成某張時，它其實也可能是現在就能打的別張（Level 5 Layered Prompt，promptLayers）；
	// 這時 Good Touch 不拿它把那個牌面從持有者的其他已提示牌排除（gtpExcluded）
	layerAlt idSet
	dist     bool // Level 8 Distribution Clue 的焦點：刻意和別處已被拿到的牌重複，Good Touch 的排除不套用在它和那張牌之間
	// sdAs：Level 3 Sarcastic Discard 公開揭露的牌面（有人棄掉同一張傳給它，大家都推得出；0 = 沒有）。Level 7 判斷
	// 「大家都知道能打 / 沒用」（screamIdents）也用它
	sdAs     idSet
	touches  int    // 被正向提示點到的次數（Level 4 Order Chop Move：點到次數不同的 1 不算同一組）
	hinted   uint16 // 點到它的提示值（位元 0–7 顏色、8–12 數字）；正向資訊的多寡（Level 5 Prompts in Multi-Color Variants）
	drawn    int    // 抽到這張牌時的事件序號（起手牌是 0；Level 5 Layered Finesse：提示之後才抽的牌不在 layer 裡）
	explicit idSet  // 只由提示本身（正向與負向）得到的可能
	poss     idSet  // 依慣例推論後的可能（隱含資訊）
	// giverOwn：這張牌第一次被提示時，給提示者自己手上被提示的牌當時的解讀（牌 ID → 解讀），
	// 用來判斷他當時知不知道自己那張是什麼（giverKnew）
	giverOwn map[int][]cand
}

// dep 是一張提示要能打出所需、但還沒被「拿到」的連接牌（prompt 或 finesse）。
type dep struct {
	player  int
	card    int // 預期打出的牌 ID
	id      ident
	finesse bool // true = finesse（應立即盲打）；false = prompt
	// layers：我（推論者）看得到、他會先打出的其他能打的牌有幾張（Level 5 Layered Finesse 的 layer，或 Hidden Finesse
	// 先被當成 prompt 打出的已提示牌）。card 是他第一張會打的牌——他看不到自己的牌，以為它就是 id
	layers int
}

// cand 是被提示焦點牌的一種可能解讀。
type cand struct {
	id   ident
	deps []dep // Level 1 最多一個；Level 2 可多個（依打出順序）
	save bool  // save clue 的解讀（不代表可以打）
}

// clueRec 記錄一次提示的推論，供之後驗證 finesse / prompt 是否兌現、或失誤時重置。
type clueRec struct {
	giver, target int
	focus         int
	cands         []cand // 接收者角度的所有可能解讀
	plan          []dep  // 我看得到焦點牌時，實際需要的連接（由我來追蹤他人是否兌現）
	blindDone     idSet  // 接收者以外的人為這個提示盲打出、兌現了連接的牌面（Layered Self-Finesse 的 selfLayer 用）
	noSelfLayer   bool   // 我計畫的接收者 Layered Self-Finesse 沒兌現（他輪到了沒盲打），之後重算計畫不再找它
	changed       []int  // 這次提示寫下隱含筆記的牌，失誤時要重置
	// fallback：需要接收者自己 self-prompt / self-finesse 的解讀。只在其他解讀都不成立後才考慮
	// （Level 2 The Self-Finesse：「only consider ... if there are no other possibilities」）
	fallback   []cand
	fpAt       []int      // 提示當下每位玩家的 finesse position（Wrong Prompt 用）
	chop       bool       // 焦點在 chop 上（Level 3 Chop-Focus 例外：這張 1 最先打）
	fresh      []int      // 這次提示點到的新牌（之後重新找連接牌時，它們不能當成焦點的連接牌）
	passed     []int      // 被認為是 finesse 對象、輪到時卻沒有盲打的人（他看到別人也有那張牌）
	passSeq    []int      // passed 對應的事件序號（他那一手）
	seq        int        // 提示時的事件序號
	stale      bool       // 別人打出了 plan 要的牌面，煙火更新後要重算 plan（replan）
	reconnect  bool       // 被盲打證明（blindProves）後，煙火更新後要照新的煙火重找接收者角度解讀的連接
	layered    []int      // Level 5：已為這個提示盲打出 layer 的玩家（大家都知道他被 finesse，之後沒接著盲打只是延後）
	promptWait int        // 我的計畫要 prompt 我看不到的已提示牌，先等這位（finesse position 上看得到就是那張）行動（deferMyPrompt）。存的是座位 +1，0 表示不必等
	saveView   []bool     // 我看得到焦點時：每位旁觀者是否可能把它讀成 save clue（interp.saveView）
	free       freeChoice // Rainbow 變體的 Free Choice（提示當下算好，重新找連接牌時沿用）
	struck     bool       // 提示之後有人打錯（筆記被重置過，有人沒盲打可能是因為這樣，passMeansMe 用）
	hint       game.Hint  // 提示的內容（Level 11 Cathy's Connecting Principle：盲打出的牌接不接得上提示）
	bluff      bool       // Level 11：已確定是 Bluff，焦點是差一張就能打的牌（cands 沒有連接牌，也不用再找）
	// Level 11：Bluff Seat 的人盲打出接不上的牌，我看不到焦點——它可能是 Bluff 的目標（bluffAlt），也可能不是合法的 Bluff 目標、
	// 是 Layered Finesse（看得到焦點的人會照它繼續盲打）。等他下一個行動揭曉（resolveBluffAlt）：bluffBy 是他的座位 +1，0 表示沒有
	bluffAlt     idSet
	bluffAssigns map[ident][]dep
	bluffBy      int
	bluffX       ident // 那次盲打出的牌面（確定是 Bluff 時 bluffDenies 用）
	anySave      bool  // Level 9 Locked Hand Save / 8 Clue Save：焦點只是被救下，不是 play clue
	push         bool  // Level 14 Trash Push：焦點是被推出來的牌（沒被點到，接收者盲打）
	fillIn       bool  // 只點到已提示牌、照拖延解讀的提示（Level 7 被 Scream 叫到、Level 9 Fill-In Clue）：不是 play clue
	readAs       idSet // 提示當下沒有 save 解讀、不需要連接牌的解讀只有一種時，那個牌面（clueReadsAs；之後各家私下的修剪不算）
	stall        bool  // Level 14：給提示者這一手在 Stall Table 嚴重度 2 以上的拖延情況（stallClue），照拖延解讀，不是 Trash Finesse
}

// state 是 AI 依公開資訊重播整局後的認知。
type state struct {
	n, me   int
	level   int          // 使用的 H-Group 慣例等級
	colors  []game.Color // 這局用到的顏色（Variant.Colors）
	all     idSet        // 這局所有可能的牌面（新牌的筆記從這裡開始）
	hints   int          // 目前的提示數（重播時追蹤，5 Stall 判斷給提示者能不能棄牌用）
	strikes int          // 目前的閃電數（重播時追蹤，Level 8 Positional Misplay 用）
	deck    int          // 目前牌堆的張數（重播時追蹤，Level 6 判斷是不是終局的拖延用）
	final   int          // 輪到我時，牌堆抽完後還剩幾回合（含我這手；-1 = 牌堆還沒抽完。sync 時取自畫面，只在我決策時有意義）
	hands   [][]int      // 每位玩家的手牌 ID，0 = 最左（最新）
	// 以下三個都用牌 ID 索引（track 讓長度涵蓋看過的每張牌；用 slice 而不是 map，查找是熱點）
	notes     []*note     // 每張牌的筆記（沒看過的牌是 nil）
	cards     []game.Card // 我看得到、或已經公開的牌面（Rank 0 = 不知道；讀 ok 用 card）
	stacks    [game.NumColors]game.Rank
	discarded [numIdents]int // 已進棄牌堆（含打錯）的張數
	recs      []*clueRec
	processed int  // 已處理的事件數
	seq       int  // 目前處理到的事件序號
	midGame   bool // 已經有人棄過牌（Early Game 結束）
	moved     bool // 已經有人行動過（Level 9：第一回合的 8 個提示不算拖延情況）
	stalled5  bool // 這個 Early Game 已經有人做過 5 Stall（Level 9：Early Game 必須做的 5 Stall 全隊只要一次）

	why   string                                     // 最近一次決策的理由（寫進對局紀錄）
	trace func(e game.Event, id int, old, new idSet) // 除錯用：筆記變化時呼叫

	sim // 推論時暫時套用的假設情境（見 sim）

	holderOf []int // 牌 ID → 持有者座位（-1 = 不在任何人手上）
	// vis[obs][i]：obs 看得到（我也知道牌面）的他人手牌中，牌面 i 的張數；visOK 為 false 時要重算
	vis   [game.MaxPlayers][numIdents]int8
	visOK bool

	excused int // Wrong Prompt：這張 finesse 的牌在這次行動不套用 Finesse Urgency（-1 = 無）
	// deferred：Level 5 Urgency Principle 的例外——這次行動（緊急的提示）可以延後盲打，不算沒接 finesse
	deferred bool

	// cmLast：每位玩家最近一次被 Chop Move 的牌。他下一次棄牌若棄掉 critical，表示那次 Chop Move 是誤會，
	// 撤銷它（Level 4 Critical Discards after a Chop Move）
	cmLast map[int][]int

	// scream：Level 7 Scream / Shout Discard 之後、被叫的人還沒行動（他這一手必須給提示，行動後才決定 Chop Move）
	scream *screamRec
	// pos：Level 8 Positional Discard / Misplay 之後、還沒等到回應（posStep）；posResp：正在處理的事件是回應它的盲打
	// （checkDeps 不拿它當其他提示的證據）
	pos     *posRec
	posResp bool
	// dda：Level 9 Double Discard Avoidance——上一位剛棄掉（或打錯）的牌只剩最後一張，可能就在下一位的 chop 上
	dda *ddaRec
	// gds：Level 10 Gentleman's Discard 之後還沒盲打出來的牌（Layered 時往右移）
	gds []gdRec
	// lastClue：最近一個行動是提示時，那個提示的紀錄（下一個行動之後清掉）。Level 11：Bluff 只能從 Bluff Seat 給，
	// 被 Bluff 的人必須在下一手盲打（Lie Principle）
	lastClue *clueRec
	// bluffCard：正在處理的盲打是 Bluff 的盲打（checkDeps 不拿它當其他提示的證據；-1 = 無）
	bluffCard int
	// earlyEnd：最近一個行動是結束 Early Game 的棄牌時，誰棄的、棄牌前有幾個提示（下一個行動之後清掉）。
	// Level 12 The Stale 1's Clue：緊接著的「1」點到的 1 若都是好的，棄牌的人必須先給
	earlyEnd *earlyEndRec
	// acted[p]：p 最近一次行動（不含抽牌）的事件序號（Level 11：他從某個提示之後還沒輪過，盲打可能是在回應那個提示）
	acted [game.MaxPlayers]int
	// blinds：有人打出（或打錯）沒被提示的牌（盲打）的紀錄（Level 7 presumedPlay：提示之後沒人盲打過可能相關的牌）
	blinds []blindRec
}

// sim 是推論時暫時套用的假設情境：解讀一次提示（實際發生或模擬）、替舊提示重新找連接牌、
// 推測別人下一手時才有值，平常全是零值。改它之前一律先 saveSim、結束時整組還原
// （defer s.saveSim()()），所以可以巢狀使用，也不會漏還原。
type sim struct {
	overlay map[int]idSet // 暫時覆蓋的筆記（例如接收者「提示後」的筆記，possOf 先讀它）

	// optimistic：模擬接收者時，把我（給提示者）看不到的自己手牌當成「可能就是需要的連接牌」。
	// 只用來判斷接收者會不會有更簡單的解讀，不能用來判斷他看不看得懂真正的牌
	optimistic bool

	// pending：解讀提示的當下，把這次被點到的牌視為已被 pendingGiver 提示（讓 Good Touch 推論立刻生效）
	pending      []int
	pendingGiver int

	touchedNow  []int // 解讀提示期間：這次被點到的牌（不在 finesse position 上）
	skipFinesse []int // 重新找連接牌時：這次提示已經輪過、沒有盲打的人（不會是他）
	noSelfLayer bool  // 找連接牌時不找接收者的 Layered Self-Finesse（clueRec.noSelfLayer）
	skipCards   []int // 重新找連接牌時：他沒盲打的那些牌（不算已經有人會打）
	// unclaimed：重新找連接牌時，這些牌被 finesse 的筆記只是我私下的推論（我自己沒盲打後替接收者重算時，我的計畫記下的牌），
	// 從接收者的角度它們還在 finesse position 上
	unclaimed   []int
	sameClue    []int // 重新找連接牌時：和焦點同一個提示點到的新牌（不能當連接牌）
	notPrompt   []int // 找連接牌時不當 prompt 候選的已提示牌（接收者假設自己看不到的那張不是連接牌）
	notPromptAs []dep // 找連接牌時，card 不當成 id 的 prompt 候選（當成別的牌面仍可以；reverseInsteadOfSelfPrompt）
	// assumeMine：推測別人的角度時，把我自己 finesse position 上看不到的牌當成「就是要的那張」（他看得到；
	// Level 5 Ambiguous Finesse：他沒盲打，是不是因為看到我有那張）
	assumeMine bool
	// ownMaybe：找連接牌時，有一張連接牌是「我自己看不到、只是可能是它」的牌（alreadyGotten）。這時我的計畫
	// 可能把同一張牌算成好幾張（例如焦點「r1 或 r2」既算 r1 又算 r2），計畫裡要我 prompt 的牌就不可靠
	ownMaybe bool

	free freeChoice // 解讀 / 重新找連接牌時：這個提示的 Free Choice（Rainbow 變體，variant_rainbow.go）

	// clueSeq：替已發生的提示重新找連接牌時，那個提示的事件序號——finesse position 照提示當下的手牌算，之後才抽到的牌不算
	clueSeq int

	// notFix：照一般的 play / save 解讀，不當成 Fix Clue（給提示者推測看不出是 Fix Clue 的旁觀者怎麼讀，evalFix）
	notFix bool

	// retouch：評估「不給新資訊」的提示（重新點已提示的牌拖延，Hard Burn）——我鎖手、要棄的已提示牌很可能是 critical 時，
	// 或我在 Double Discard Situation、沒有別的拖延提示時（discard）
	retouch bool

	// ddaHolderView：模擬最後那張的持有者怎麼讀（他看不到自己的牌，以為 Double Discard Situation 成立，ddaRec.holder）
	ddaHolderView bool
	// clueEx：正在解讀的提示讓接收者每張手牌剩下的 explicit 資訊（還沒寫進筆記；ddaMine 用來把這次提示的負向資訊算進去）
	clueEx map[int]idSet
}

// saveSim 存下目前的假設情境，回傳還原它的函式。
func (s *state) saveSim() (restore func()) {
	saved := s.sim
	return func() { s.sim = saved }
}

func newState(v game.PlayerView, level int) *state {
	s := &state{
		n:         v.NumPlayers,
		me:        v.Seat,
		level:     level,
		colors:    v.Colors(),
		all:       suitIdents(v.Variant),
		hints:     game.MaxHints,
		excused:   -1,
		bluffCard: -1,
		hands:     make([][]int, v.NumPlayers),
		cmLast:    map[int][]int{},
	}
	for p, h := range v.Hands {
		for _, vc := range h {
			s.hands[p] = append(s.hands[p], vc.Card.ID)
		}
	}
	// 從目前狀態往回倒推出開局（手牌、煙火、棄牌），之後再從頭重播所有事件
	s.stacks = v.Fireworks
	for _, c := range v.Discards {
		s.discarded[identOfCard(c)]++
	}
	for i := len(v.Log) - 1; i >= 0; i-- {
		e := v.Log[i]
		switch e.Type {
		case game.EvDraw:
			s.hands[e.Player] = s.hands[e.Player][1:]
		case game.EvMisplay:
			s.strikes--
			fallthrough
		case game.EvPlay, game.EvDiscard:
			s.hands[e.Player] = slices.Insert(s.hands[e.Player], e.Slot, e.Card.ID)
			if e.Type == game.EvPlay {
				s.stacks[e.Card.Color] = e.Card.Rank - 1
			} else {
				s.discarded[identOfCard(e.Card)]--
			}
		}
	}
	s.hints = initialHints(v)
	s.strikes = v.Strikes
	s.deck = v.DeckSize
	s.final = v.FinalTurnsLeft
	for _, e := range v.Log {
		if e.Type == game.EvDraw {
			s.deck++
		}
	}
	for p, h := range s.hands {
		for _, id := range h {
			s.track(id)
			s.notes[id] = s.newNote()
			s.notes[id].start = true
			s.holderOf[id] = p
		}
	}
	return s
}

// initialHints 回傳開局的提示數：正常對局是 8；從 8 照紀錄推算和目前畫面不符時（測試直接改了提示數），
// 改從目前的提示數往回推（打出 5 是否回收提示無法確定，當成有回收）。
func initialHints(v game.PlayerView) int {
	fwd := game.MaxHints
	for _, e := range v.Log {
		switch {
		case e.Type == game.EvHint:
			fwd--
		case e.Type == game.EvDiscard, e.Type == game.EvPlay && e.Card.Rank == game.MaxRank:
			fwd = min(fwd+1, game.MaxHints)
		}
	}
	if fwd == v.Hints {
		return game.MaxHints
	}
	h := v.Hints
	for i := len(v.Log) - 1; i >= 0; i-- {
		switch e := v.Log[i]; {
		case e.Type == game.EvHint:
			h++
		case e.Type == game.EvDiscard, e.Type == game.EvPlay && e.Card.Rank == game.MaxRank:
			h = max(h-1, 0)
		}
	}
	return h
}

// track 讓用牌 ID 索引的 slice 涵蓋 id。
func (s *state) track(id int) {
	for len(s.notes) <= id {
		s.notes = append(s.notes, nil)
		s.cards = append(s.cards, game.Card{})
		s.holderOf = append(s.holderOf, -1)
	}
}

// setCard 記下看得到或已公開的牌面。
func (s *state) setCard(c game.Card) {
	s.track(c.ID)
	s.cards[c.ID] = c
}

// note 回傳牌 id 的筆記（沒看過的牌回傳 false）。
func (s *state) note(id int) (*note, bool) {
	if id < 0 || id >= len(s.notes) || s.notes[id] == nil {
		return nil, false
	}
	return s.notes[id], true
}

// card 回傳我知不知道牌 id 的牌面。
func (s *state) card(id int) (game.Card, bool) {
	if id < 0 || id >= len(s.cards) || s.cards[id].Rank == 0 {
		return game.Card{}, false
	}
	return s.cards[id], true
}

func (s *state) newNote() *note { return &note{explicit: s.all, poss: s.all, giver: -1} }

// got 記錄這張牌第一次被拿到（提示或 finesse）的人與時間。
func (s *state) got(id, giver int) {
	if n := s.notes[id]; n.giver < 0 {
		n.giver, n.seq = giver, s.seq
	}
}

// sync 讀進目前看得到的牌面，並處理上次之後的新事件。
func (s *state) sync(v game.PlayerView) {
	s.final = v.FinalTurnsLeft
	for p, h := range v.Hands {
		for _, vc := range h {
			if p != s.me && vc.Visible {
				s.setCard(vc.Card)
			}
		}
	}
	// 事件公開的牌面：別人手上的牌我當時就看得到，先全部記下；我自己打出 / 棄掉的牌，處理到那個事件時才記
	// （一次補處理多個事件時，不能在處理較早的事件時就「知道」自己手上後來才公開的牌）
	mine := func(e game.Event) bool {
		return e.Player == s.me && (e.Type == game.EvPlay || e.Type == game.EvMisplay || e.Type == game.EvDiscard)
	}
	for _, e := range v.Log[s.processed:] {
		if e.Card.Rank != 0 && !mine(e) {
			s.setCard(e.Card)
		}
	}
	s.visOK = false
	for _, e := range v.Log[s.processed:] {
		if e.Card.Rank != 0 && mine(e) {
			s.setCard(e.Card)
		}
		s.seq++
		var before map[int]idSet
		if s.trace != nil {
			before = map[int]idSet{}
			for id, n := range s.notes {
				if n != nil {
					before[id] = n.poss
				}
			}
		}
		s.apply(e)
		s.visOK = false
		s.commitNotes()
		// 我對自己焦點牌的推論（commitNotes）可能排除了某些解讀，剩下的都要同一張別人的 finesse 牌時，記下它
		for _, rec := range s.recs {
			if rec.target == s.me {
				s.markCommon(rec)
			}
		}
		s.markExcessOnes()
		for id, old := range before {
			if n := s.notes[id]; n.poss != old && s.holder(id) >= 0 {
				s.trace(e, id, old, n.poss)
			}
		}
	}
	s.processed = len(v.Log)
}

func (s *state) apply(e game.Event) {
	// Level 7：上一位做了 Scream / Shout Discard，這是被叫的人的行動（抽牌不算）：行動後照他做了什麼決定 Chop Move
	if sc := s.scream; sc != nil && e.Type != game.EvDraw {
		p3Chop := s.publicChop((sc.target+1)%s.n, nil)
		p3Fin := p3Chop >= 0 && s.notes[p3Chop].finessed
		defer func() {
			if s.scream == sc {
				s.scream = nil
			}
			s.resolveScream(sc, e, p3Chop, p3Fin)
		}()
	}
	if e.Type != game.EvDraw {
		defer func() { s.moved, s.acted[e.Player] = true, s.seq }()
	}
	if ended := s.earlyEnd; e.Type != game.EvDraw {
		defer func() {
			if s.earlyEnd == ended {
				s.earlyEnd = nil
			}
		}()
	}
	// Level 9：Double Discard Avoidance 只管上一位棄牌後的下一個行動（抽牌不算）
	if dd := s.dda; dd != nil && e.Type != game.EvDraw {
		defer func() {
			if s.dda == dd {
				s.dda = nil
			}
		}()
	}
	// Level 11：上一個行動是提示時，這是它之後的第一個行動（Bluff 只在這一手兌現）
	var justClued *clueRec
	if e.Type != game.EvDraw {
		justClued, s.lastClue = s.lastClue, nil
	}
	// Level 8：Positional Discard / Misplay 之後的行動，記下有沒有回應
	resp := s.posResponse(e)
	s.posStep(e)
	switch e.Type {
	case game.EvHint:
		s.deferred = s.deferrable(e)
		s.checkDeps(e, -1)
		s.deferred = false
		s.onClue(e)
		s.hints--
	case game.EvPlay, game.EvMisplay, game.EvDiscard:
		if n, ok := s.note(e.Card.ID); e.Type != game.EvDiscard && (!ok || !n.clued) {
			s.blinds = append(s.blinds, blindRec{seq: s.seq, player: e.Player, id: identOfCard(e.Card), ok: e.Type == game.EvPlay})
		}
		// Level 7：照他棄牌前（大家看到的）手牌判斷是不是 Scream / Shout Discard
		var scream *screamRec
		var rtrash *reverseTrash
		tocm, tocmChop := -1, -1
		if e.Type == game.EvDiscard {
			scream = s.detectScream(e.Player, e.Card.ID)
			// Level 14 Reverse Trash Finesse / Forced Gentleman's Discard Chop Move：照他棄牌前的手牌與解讀判斷
			rtrash = s.detectReverseTrash(e)
			// Level 14 Trash Order Chop Move：照他棄牌前的手牌算跳過了幾張已知垃圾
			if tocm = s.trashOrderTarget(e.Player, e.Card.ID); tocm >= 0 {
				tocmChop = s.publicChop(tocm, nil)
			}
		}
		pos := s.detectPositional(e, resp)
		// Level 4 The Order Chop Move：要在打出前（照他打牌前的手牌）算他跳過了幾張 1
		ocmTarget := -1
		if e.Type == game.EvPlay && s.knows(lvChopMove) {
			if k := s.ocmSkip(e.Player, e.Card.ID); k > 0 && k < s.n {
				ocmTarget = (e.Player + k) % s.n
			}
		}
		var wpRec *clueRec
		var wpCard int
		var wpIDs idSet
		if e.Type == game.EvMisplay && s.knows(lvWrongPrompt) {
			wpCard, wpIDs, wpRec = s.wrongPrompt(e.Player, e.Card.ID)
		}
		if wpRec != nil {
			s.excused = wpCard // 他這次打錯是因為 Wrong Prompt，不算沒盲打那張 finesse 的牌
		}
		// Level 11：Bluff Seat 的下一位盲打出接不上提示的牌——Bluff，焦點是差一張就能打的牌（先於其他推論）
		s.bluffCard = -1
		s.resolveBluffAlt(e)
		if e.Type == game.EvPlay && !resp && s.detectBluff(e, justClued) {
			s.bluffCard = e.Card.ID
		}
		// Level 14 Trash Finesse / Trash Bluff（一般的 Bluff 優先）：焦點是垃圾，這次盲打不當其他提示的證據
		if e.Type == game.EvPlay && !resp && s.bluffCard < 0 {
			if rec := s.detectTrashFinesse(e, justClued); rec != nil {
				s.bluffCard = e.Card.ID
				s.applyTrashFinesse(rec, e.Card.ID)
			}
		}
		var connRecs, eitherWay []*clueRec
		var origin *clueRec
		blindDenied := s.blindDenied(e, resp)
		if e.Type == game.EvPlay {
			origin = s.finesseOrigin(e.Card.ID, identOfCard(e.Card))
			connRecs = s.recsWanting(e.Card.ID)
			eitherWay = s.receiverHadIt(connRecs, e.Card.ID, identOfCard(e.Card))
		}
		certain := s.certainDiscard(e)
		sarcDenied := s.sarcasticDenied(e)
		if e.Type == game.EvPlay {
			s.focusPlayed(e.Card.ID)
		}
		s.posResp = resp
		s.deferred = s.feedDeferrable(e)
		s.checkDeps(e, e.Card.ID)
		s.deferred = false
		s.stepGD(e)
		s.excused, s.posResp, s.bluffCard = -1, false, -1
		if e.Type == game.EvPlay {
			s.revealGTP(e.Card.ID, identOfCard(e.Card), origin)
			for _, id := range blindDenied {
				s.notes[id].poss &^= setOf(identOfCard(e.Card))
			}
			if sarcDenied >= 0 {
				s.notes[sarcDenied].poss &^= setOf(identOfCard(e.Card))
			}
			s.revealConnection(connRecs, e.Card.ID, identOfCard(e.Card))
			s.revealToReceiver(eitherWay, e.Card.ID, identOfCard(e.Card))
		}
		sarcastic := false
		if e.Type == game.EvDiscard {
			s.focusDiscarded(e.Card.ID)
			sarcastic = s.sarcastic(e, certain)
			s.undoChopMove(e)
		}
		s.removeCard(e.Player, e.Card.ID)
		id := identOfCard(e.Card)
		switch e.Type {
		case game.EvPlay:
			s.stacks[e.Card.Color] = e.Card.Rank
			if e.Card.Rank == game.MaxRank && s.hints < game.MaxHints {
				s.hints++
			}
		case game.EvMisplay:
			s.discarded[id]++
			s.strikes++
			if wpRec != nil {
				s.applyWrongPrompt(wpCard, wpIDs, wpRec)
			} else {
				s.onStrike(e.Card.ID)
				for _, rec := range s.recs {
					rec.struck = true
				}
			}
		case game.EvDiscard:
			s.discarded[id]++
			// Early Game 是有人棄掉 chop 之前（Level 1）：棄掉已被提示的牌（已知垃圾、Sarcastic Discard、鎖手被迫）不算
			// （Level 9：「only ended when the first completely unknown card is discarded」）
			if !s.gotten(e.Card.ID) {
				if !s.midGame {
					s.earlyEnd = &earlyEndRec{player: e.Player, hints: s.hints}
				}
				s.midGame = true
			}
			s.hints = min(s.hints+1, game.MaxHints)
		}
		if ocmTarget >= 0 {
			if c := s.chop(ocmTarget); c >= 0 {
				s.chopMove(ocmTarget, []int{c})
			}
		}
		if tocmChop >= 0 && s.holder(tocmChop) == tocm && !s.notes[tocmChop].cm {
			s.chopMove(tocm, []int{tocmChop})
		}
		if rtrash != nil {
			s.applyReverseTrash(rtrash, e)
		}
		if scream != nil {
			s.scream = scream
		}
		if pos != nil {
			s.pos = pos
		}
		if e.Type != game.EvPlay {
			s.dda = s.detectDDA(e.Player, id, sarcastic)
		}
		s.afterPlay(e)
	case game.EvDraw:
		s.deck--
		s.hands[e.Player] = slices.Insert(s.hands[e.Player], 0, e.Card.ID)
		s.track(e.Card.ID)
		s.holderOf[e.Card.ID] = e.Player
		s.notes[e.Card.ID] = s.newNote()
		s.notes[e.Card.ID].drawn = s.seq
	}
}

func (s *state) removeCard(p, id int) {
	if i := slices.Index(s.hands[p], id); i >= 0 {
		s.hands[p] = slices.Delete(s.hands[p], i, i+1)
	}
	s.holderOf[id] = -1
}

func (s *state) holder(id int) int {
	if id < 0 || id >= len(s.holderOf) {
		return -1
	}
	return s.holderOf[id]
}

// see 回傳 obs 這個座位能否看到牌 id 的牌面（以我知道的資訊為限）。
func (s *state) see(obs, id int) (ident, bool) {
	if s.holder(id) == obs {
		return 0, false
	}
	c, ok := s.card(id)
	if !ok {
		return 0, false
	}
	return identOfCard(c), true
}

func (s *state) possOf(id int) idSet {
	if p, ok := s.overlay[id]; ok {
		return p
	}
	return s.notes[id].poss
}

// gotten 回傳這張牌是否已被「拿到」（被提示或被 finesse）。
func (s *state) gotten(id int) bool { n := s.notes[id]; return n.clued || n.finessed }

// live：被拿到、而且不是已知沒用的牌（Good Touch 的「別處已被拿到」只算這種）。
func (s *state) live(id int) bool { return s.gotten(id) && !s.notes[id].bad }

// chop 是最右邊沒被提示、沒被 finesse、也沒被 Chop Move 的牌；沒有則回傳 -1（鎖手：牌全被提示或 Chop Move）。
func (s *state) chop(p int) int {
	h := s.hands[p]
	for i := len(h) - 1; i >= 0; i-- {
		if !s.gotten(h[i]) && !s.notes[h[i]].cm {
			return h[i]
		}
	}
	return -1
}

// layerSlot：rec 提示當下就在 p 手上、還沒被拿到的牌中最左邊那張（不含 skip 與 used）。Level 5 Layered / Hidden Finesse：
// 盲打（或當成 prompt 打出）的牌是別張能打的牌時，真正的牌在這裡（之後才抽到的牌不算）。沒有則回傳 -1。
// 被同一個提示 finesse 的牌也算空的：同一人的 Double / Triple Finesse 打出 layer 後整串往右移一張（shiftLayered）。
func (s *state) layerSlot(rec *clueRec, p, skip int, used []int) int {
	// 被別的提示 finesse、等的正是這次打出的牌面的牌（例如另一個 Layered Finesse 把它當 layer、記成 w4，而 w4 剛從別張打出）：
	// 那個 finesse 已經用不到它，它是空的（使用者回報 20261020-155423 t44：紅色要 AI-1 layer w4 再打 r2，白色又把 r2 那張當 layer、
	// 要後面的 w4；AI-1 打出 w4 後 r2 的承諾跳過 r2 那張、落在真正的 w4 上，t47 把 w4 當 r2 盲打）
	var freed ident
	freedOK := false
	if c, ok := s.card(skip); ok {
		freed, freedOK = identOfCard(c), true
	}
	for _, id := range s.hands[p] {
		n := s.notes[id]
		if id == skip || n.drawn > rec.seq || slices.Contains(used, id) {
			continue
		}
		if !s.gotten(id) || n.finessed && n.finRec == rec && !n.clued {
			return id
		}
		if t, ok := n.poss.single(); freedOK && ok && t == freed && n.finessed && !n.clued {
			return id
		}
	}
	return -1
}

// finessePos 是最左邊沒被提示、也沒被 finesse 的牌；沒有則回傳 -1。
func (s *state) finessePos(p int) int {
	for _, id := range s.hands[p] {
		if !s.gotten(id) {
			return id
		}
	}
	return -1
}

// ---- 牌面性質 ----

func (s *state) played(i ident) bool { return i.rank() <= s.stacks[i.color()] }

// dead 回傳 i 是否因為前面某張牌全被棄光而永遠打不出去。
func (s *state) dead(i ident) bool {
	for r := s.stacks[i.color()] + 1; r < i.rank(); r++ {
		if s.discarded[identOf(i.color(), r)] >= identOf(i.color(), r).copies() {
			return true
		}
	}
	return false
}

func (s *state) trash(i ident) bool { return s.played(i) || s.dead(i) }

// critical 回傳 i 是否為最後一張（其他複本都已棄掉）。
func (s *state) critical(i ident) bool {
	return !s.trash(i) && s.discarded[i] == i.copies()-1
}

func (s *state) playableNow(i ident) bool { return i.rank() == s.stacks[i.color()]+1 }

func (s *state) useful() idSet {
	var u idSet
	for _, i := range s.all.list() {
		if !s.trash(i) {
			u |= 1 << i
		}
	}
	return u
}

func (s *state) knownPlayable(id int) bool {
	if s.notes[id].bad {
		return false
	}
	p := s.myPoss(id)
	for _, i := range p.list() {
		if !s.playableNow(i) {
			return false
		}
	}
	return p != 0
}

func (s *state) knownTrash(id int) bool {
	if s.notes[id].bad {
		return true
	}
	p := s.myPoss(id)
	for _, i := range p.list() {
		if !s.trash(i) && !s.visibleGotten(i, id) {
			return false
		}
	}
	return p != 0
}

// ---- 他人角度：這張牌的持有者自己知道能打嗎 ----

func (s *state) holderKnowsPlayable(id int) bool {
	if s.notes[id].bad {
		return false
	}
	p := s.possOf(id)
	for _, i := range p.list() {
		if !s.playableNow(i) {
			return false
		}
	}
	return p != 0
}
