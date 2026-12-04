package hgroup

import "hanabi/game"

// MaxLevel 是目前已實作的最高慣例等級。
const MaxLevel = 14

// Levels 是 H-Group 的 25 個慣例等級名稱（Levels[0] = Level 1）。
var Levels = [...]string{
	"基礎 Fundamentals",
	"基本技巧 Basic Moves",
	"基本策略 Basic Strategy",
	"Chop Moves",
	"中階 Finesse",
	"Tempo Clues",
	"最後手段 Last Resorts",
	"終局 End-Game",
	"拖延 Stalling",
	"特殊棄牌 Special Discards",
	"Bluffs",
	"情境 Context",
	"中階 Bluff",
	"垃圾牌技巧 Trash Moves",
	"Double Bluffs",
	"Ejections & Discharges",
	"重複牌技巧 Dupe Tech",
	"消去法 Elimination",
	"5 的技巧 5 Tech",
	"進階技巧 Advanced Moves",
	"Ignition",
	"緊急棄牌 Emergency Discards",
	"Charms & 其他",
	"非必要行動 Unnecessary Moves",
	"優先順序 Priority",
}

// 各技巧從哪個 H-Group 等級開始。低於該等級的 AI 不給、也不那樣解讀（s.knows）。
const (
	lvMultiConnect      = 2  // 一個提示多張連接牌：Double / Triple Prompt、Double Finesse、Prompt + Finesse
	lvReverseFinesse    = 2  // Reverse Finesse：finesse 接收者之後的人
	lvSelfFinesse       = 2  // Self-Finesse：finesse 接收者自己（以及 finesse 對象讓給看得到的後一位）
	lvFiveStall         = 2  // 5 Stall
	lvWrongPrompt       = 2  // Wrong Prompt
	lvMultipleOnes      = 3  // Playing Multiple 1's（出牌順序、焦點、多出來的 1）
	lvFixClue           = 3  // Fix Clue（含 Stop Clue；Misplay Cost Principle 的修正）
	lvSarcastic         = 3  // Sarcastic Discard
	lvInfoLock          = 3  // Information Lock on In-Between Cards
	lvChopMove          = 4  // Chop Moves：Trash / 5's / Order Chop Move
	lvQueuedFinesse     = 5  // Queued Finesse：finesse 手上已有待打 finesse 牌的人，照提示先後盲打
	lvLayeredFinesse    = 5  // Layered / Clandestine Finesse：盲打出別張能打的牌時，繼續盲打下一張
	lvHiddenFinesse     = 5  // Hidden Finesse：被 prompt 的牌打出是別張能打的牌時，真正的牌在 finesse position
	lvUrgency           = 5  // Urgency Principle 與 Ambiguous Finesse：該盲打的人沒打（又不是在做緊急的事），就是我
	lvMultiPrompt       = 5  // Prompts in Multi-Color Variants：prompt 正向資訊最多的已提示牌（彩虹等多色變體）
	lvTempo             = 6  // Tempo Clues：Focus Shifting、Valuable Tempo Clue、Tempo Clue Chop Move（TCCM 優先於 Trash Chop Move）
	lvScream            = 7  // Scream / Shout Discard Chop Move 與 Generation Discard
	lvCMBlindPlay       = 7  // 很可能能打、還能承受閃電時盲打 Chop Moved 的牌
	lvEndGame           = 8  // 終局（pace < 人數）：不 Chop Move（像 Chop Move 的提示改當拖延）、不 Scream / Shout / Generation Discard
	lvStall             = 9  // Stalling：Stall Table 的拖延情況與嚴重度、Double Discard Avoidance
	lvGentleman         = 10 // Gentleman's Discard（含 Layered）與 Baton Discard：棄掉被拿到的牌，傳到另一張所在的 finesse position
	lvCertain           = 10 // Sarcastic Finesse、Certain Finesse / Certain Discard：finesse 可能和給提示者不確定的已提示牌重複
	lvBluff             = 11 // Bluff / Self-Bluff（只從 Bluff Seat）、Cathy's Connecting Principle、Guide Principle
	lvFocusInversion    = 12 // Focus Inversion：點到 chop 的提示，chop 依提示資訊不可能是 play clue（顏色時 Self-Finesse 不算），焦點改成最左邊的新牌
	lvDupResponsibility = 12 // Duplication Responsibility 的平手規則：可能重複的張數一樣多時，提示資訊比較不明確的人負責（基本規則所有等級都用）
	lvStale1s           = 12 // The Stale 1's Clue：結束 Early Game 的棄牌之後緊接著的「1」點到兩張以上的 1，照順序會先打的那張是壞的
	lv3Bluff            = 13 // 3 Bluff（含 Hard 3 Bluff）：任何之後有用、還不能打的 3 都是合法的 Bluff 目標
	lvCritColorBluff    = 13 // Critical Color Bluff：顏色提示點到之前沒被提示的 critical 非 5，也是合法的 Bluff 目標
	lvHardBluff         = 13 // Hard Bluff：Bluff 和同色的 finesse + prompt 分不出來時兩種都記下，先不打
	lvKnownBluff        = 13 // Known Bluff：Bluff Seat 的人知道自己沒有連接牌、看不出別的解釋，仍盲打 finesse position
	lvGoodTouchBluff    = 13 // Good Touch Bluff：接得上的那張已在我手上被提示，給提示者才會這樣給——我那張就是它
	lvTrashOrder        = 14 // Trash Order Chop Move、Shout Discard Order Chop Move：跳過左邊的已知垃圾、棄別張，後面第幾位 Chop Move
	lvTrashPush         = 14 // Trash Push（含 Trash Push Prompt / Finesse）：只點到 chop 上的垃圾，新的 chop 要立刻打出
	lvTrashFinesse      = 14 // Trash Finesse / Trash Bluff：接收者會把垃圾焦點當成能打的牌，中間的人盲打；焦點與新牌是垃圾，右邊的牌 Chop Move
	lvReverseTrash      = 14 // Reverse Trash Finesse、Forced Gentleman's Discard Chop Move：可能是反向的 Trash Finesse 時接收者立刻棄掉焦點
)

// knows：這個 AI 的等級已經學到從 lv 開始的技巧。
func (s *state) knows(lv int) bool { return s.level >= lv }

// Bot 是依 H-Group 慣例行動的 AI。只透過 PlayerView 取得資訊。
type Bot struct {
	name  string
	level int
	s     *state
}

// New 建立一個使用指定慣例等級的 AI；超過已實作的等級時以 MaxLevel 行動。
func New(name string, level int) *Bot {
	return &Bot{name: name, level: min(max(level, 1), MaxLevel)}
}

func (b *Bot) Name() string { return b.name }

// Why 回傳最近一次行動的理由（寫進對局紀錄用）。
func (b *Bot) Why() string {
	if b.s == nil {
		return ""
	}
	return b.s.why
}

// Observe 只更新筆記、不做決定：讓代打用的 AI 和其他 AI 一樣每個回合跟上局面（console 的 a 指令）。
func (b *Bot) Observe(v game.PlayerView) {
	if b.s == nil {
		b.s = newState(v, b.level)
	}
	b.s.sync(v)
}

func (b *Bot) Act(v game.PlayerView) game.Action {
	if b.s == nil {
		b.s = newState(v, b.level)
	}
	b.s.sync(v)
	return b.s.decide(v)
}
