package hgroup

import (
	"slices"

	"hanabi/game"
)

// turn 是一次決策中各步驟共用的資料（需要時才算）。
type turn struct {
	v         game.PlayerView
	evs       []clueEval // 所有可給的提示的評估（沒有提示 token 時是空的）
	evsDone   bool
	ocm       int // Level 4 Order Chop Move 要打的牌的位置（-1 = 沒有）
	ocmTarget int // 它保護的是誰的 chop
	ocmDone   bool
	heldPlay  bool // 有確定能打的牌，但打出後下一位會把壞掉的牌當成能打（playOrFix 找不到修法），這手先不打
}

func (t *turn) clues(s *state) []clueEval {
	if !t.evsDone {
		t.evsDone = true
		if t.v.Hints > 0 {
			t.evs = s.allClues()
		}
	}
	return t.evs
}

// orderChopMove 回傳這手能做的 Order Chop Move（Level 4：照順序該打的 1 跳過幾張，就保護後面第幾位的 chop，不花提示）。
func (t *turn) orderChopMove(s *state) (slot, target int) {
	if !t.ocmDone {
		t.ocmDone = true
		t.ocm, t.ocmTarget = -1, -1
		if s.knows(lvChopMove) {
			t.ocm, t.ocmTarget = s.orderChopMove()
		}
	}
	return t.ocm, t.ocmTarget
}

// decideStep 是決策的一步：成立時回傳要做的行動與理由（寫進對局紀錄），不成立就輪到下一步。
type decideStep func(s *state, t *turn) (game.Action, string, bool)

// decideSteps 是決策的優先順序，由上而下第一個成立的就是這手的行動；最後的棄牌一定成立。
var decideSteps = []decideStep{
	(*state).stepPositional,        //    Level 8 回應 Positional Discard / Misplay（只在這一手有效）
	(*state).stepReverseTrash,      //    Level 14 可能是 Reverse Trash Finesse：提示後的第一個行動就棄掉焦點
	(*state).stepDeferFinesse,      //    Level 5 Urgency Principle 的例外：下一位要棄掉必須保留的 chop，先救再盲打
	(*state).stepFinesseBlindPlay,  // 1. 被 finesse 的牌立刻盲打（Finesse Urgency）
	(*state).stepOrderChopMoveNext, //    Order Chop Move 能保護下一位必須保留的 chop：比給他提示好
	(*state).stepUrgentSave,        // 2. 下一位要棄掉必須保留的 chop：就算自己有牌可打也先救
	(*state).stepEmergencyDiscard,  //    Level 7 提示 0 個時：Generation Discard、Scream / Shout Discard Chop Move
	(*state).stepSarcasticDiscard,  //    Level 3 Sarcastic Discard
	(*state).stepFixMisplay,        //    Level 3 Misplay Cost Principle：隊友會打錯
	(*state).stepOrderChopMove,     //    Order Chop Move 保護後面其他人的 chop
	(*state).stepStallBeforePlay,   //    Level 8 終局：有隊友的牌來不及打完時先拖延，自己的牌晚點打
	(*state).stepPlay,              // 3. 打出確定能打的牌（例外：先給有時效的 play clue）
	(*state).stepPlayOrSaveClue,    // 4. play clue 優先於 5. save clue
	(*state).stepFixGoodTouch,      //    Level 3：其他違反 Good Touch 的牌
	(*state).stepEarlyTrash,        //    Early Game：先棄已被提示的已知垃圾（先於 5 Stall）
	(*state).stepFiveStall,         //    Early Game：5 Stall 代替棄牌
	(*state).stepLastRoundGamble,   //    最後一輪賭一張最可能能打的被提示牌
	(*state).stepPlayChopMoved,     //    Level 7 盲打很可能能打的 Chop Moved 牌（還能承受閃電時）
	(*state).stepStallAtMaxHints,   // 6. 提示滿 8 不能棄牌：拖延提示
	(*state).stepEndgameBurn,       //    終局被迫拖延（Level 8 Burning，所有等級都用）
	(*state).stepDiscard,           // 7. 棄牌
}

const feedWhy = "下一位鎖手：不讓他停在 0 個提示（他的 Anxiety Play 會打錯），棄牌換一個提示給他"

func (s *state) decide(v game.PlayerView) game.Action {
	t := &turn{v: v}
	// Level 7：被 Scream / Shout Discard 叫到的人這一手不能棄牌，必須給提示（先照平常的順序找 play / save clue，
	// 沒有就拖延：5 Stall 或補已提示牌的資訊）
	// 原文的「must give a clue」是為了不讓他棄 chop：他確定有牌可打（例如被 finesse、該盲打的牌）時照樣打牌，
	// chop 照樣被 Chop Move（使用者的判斷，20261124-171446 t16：AI-2 分不出 Reverse Finesse 而 Scream，AI-3 確定要盲打 B1）。
	// Generation Discard 例外：棄牌就是要他提示再下一位
	mustClue := s.screamed(s.me) && v.Hints > 0
	onlyClue := mustClue && s.scream.gen == 1
	var anxious *game.Action // 被跳過的、用掉最後一個提示的提示
	anxiousWhy := ""
	for _, step := range decideSteps {
		a, why, ok := step(s, t)
		if !ok || mustClue && (a.Type == game.ActDiscard || onlyClue && a.Type != game.ActHint || s.misreadAsGeneration(a)) {
			continue
		}
		// 用掉最後一個提示的提示被 Anxiety Play 擋下後，後面的步驟不能改給別的提示：一樣用掉最後一個提示，下一位
		// 必須保留的 chop 照樣沒人救（他提示 0 個、沒牌可打，只能棄它）。棄牌換提示，賭他拿去提示別人、不棄 chop
		// （使用者的判斷。使用者回報 20261127-115815 t36：救使用者 chop 上最後一張 Y4 的提示會讓他鎖手而被擋下，
		// AI-3 改用最後一個提示點 AI-2 的 G3，使用者只能棄掉 Y4）
		if anxious != nil && a.Type == game.ActHint && s.nextDiscardsSave() {
			continue
		}
		// Level 9 The Anxiety Play：這一手之後下一位鎖手、提示 0 個，他就會打出最可能能打的牌；那張其實不能打時，
		// 必須棄牌換一個提示給他（原文：「you have to discard to generate a clue for them」；不能被下面的 Scream 改回打牌）。
		// 用掉最後一個提示的是提示時，先看後面的步驟有沒有別的事可做：打出確定能打的牌不會用掉提示（打出 5 還換回一個），
		// 比棄牌好（使用者回報 20261030-145128 t42：AI-1 有確定能打的 W5，卻棄掉已提示的 B3 換提示）
		if s.leavesLockedAnxious(a, v.Hints) {
			if a.Type == game.ActHint && !mustClue {
				if anxious == nil {
					anxious, anxiousWhy = &a, why
				}
				continue
			}
			if slot := s.feedSlot(); slot >= 0 {
				s.why = feedWhy
				return s.notPositional(game.Discard(slot))
			}
		}
		if !positionalWhy(why) {
			a = s.notPositional(a)
		}
		a = s.notTrashOrder(a, why)
		// Level 7：這次棄牌會被當成 Scream / Shout Discard，我卻不是要救人：改打確定能打的牌
		if a.Type == game.ActDiscard && s.unintendedScream(a.Slot) {
			if slot := s.screamAvoidPlay(); slot >= 0 {
				a, why = game.Play(slot), "打出確定能打的牌（棄牌會被當成 Scream Discard）"
			}
		}
		s.why = why
		return a
	}
	if anxious != nil {
		if slot := s.feedSlot(); slot >= 0 {
			s.why = feedWhy
			return s.notPositional(game.Discard(slot))
		}
		s.why = anxiousWhy
		return *anxious
	}
	if mustClue {
		s.why = "被 Scream Discard 叫到，不能棄牌：拖延提示"
		evs := slices.DeleteFunc(slices.Clone(t.clues(s)), func(e clueEval) bool { return s.misreadAsGeneration(e.act) })
		if len(evs) == 0 {
			evs = t.clues(s)
		}
		return s.stall(evs)
	}
	panic("decide：棄牌那一步一定成立")
}

// notPositional（Level 8）：這次棄牌會被當成 Positional Discard，我卻不是要叫人盲打：改棄該棄的牌（已知垃圾或 chop）。
// Anxiety Play 的棄牌換提示也一樣（自我對局 5 人局 seed 700：私下知道是垃圾的牌被當成 Positional Discard，有人盲打錯）。
func (s *state) notPositional(a game.Action) game.Action {
	if a.Type == game.ActDiscard && s.posDiscardLike(s.me, s.hands[s.me][a.Slot]) {
		if exp := s.posExpected(s.me); exp >= 0 {
			return game.Discard(slices.Index(s.hands[s.me], exp))
		}
	}
	return a
}

func (s *state) stepFinesseBlindPlay(t *turn) (game.Action, string, bool) {
	if slot := s.certainSlot(t.v); slot >= 0 {
		return game.Discard(slot), "Certain Discard：要我盲打的牌就是給提示者那張不確定的已提示牌，棄掉傳回給他", true
	}
	if ids := s.blindPlayOrder(); len(ids) > 0 {
		return game.Play(slices.Index(s.hands[s.me], ids[0])), "finesse 盲打", true
	}
	return game.Action{}, "", false
}

const ocmWhy = "Order Chop Move：不照順序打 1，保護後面玩家 chop 上必須保留的牌"

func (s *state) stepOrderChopMoveNext(t *turn) (game.Action, string, bool) {
	t.clues(s)
	if ocm, target := t.orderChopMove(s); ocm >= 0 && target == (s.me+1)%s.n && !s.ocmExposes(t, target) {
		return s.playOrFix(t, ocm, ocmWhy)
	}
	return game.Action{}, "", false
}

// ocmExposes：Order Chop Move 保護了下一位的 chop 後，他的新 chop 也是必須保留的牌（他下一手沒牌可打就會棄它），
// 而有一個提示能把兩張一起保住：交給 stepUrgentSave 給那個提示（策略，和 urgentSave 的 exposes 同一個道理）。
// 使用者回報 20261109-114254 t3：AI-2 用 Order Chop Move 保護使用者 chop 上的 Y5，新 chop 是 W5，
// 使用者接著就得棄掉一張 5；「5」點到 slot 4、5 可以兩張一起救。
func (s *state) ocmExposes(t *turn, p int) bool {
	chop := s.chop(p)
	nc := s.chopAfter(p, []int{chop})
	if chop < 0 || nc < 0 || !s.needsSave(p, nc) || s.willPlay(p) {
		return false
	}
	_, ok := best(t.clues(s), func(e clueEval) bool {
		return !e.misleads && (e.kind == kindPlay || e.kind == kindSave || e.kind == kindChopMove) &&
			e.covers(p, chop) && e.covers(p, nc)
	})
	return ok
}

func (s *state) stepOrderChopMove(t *turn) (game.Action, string, bool) {
	if ocm, _ := t.orderChopMove(s); ocm >= 0 {
		return s.playOrFix(t, ocm, ocmWhy)
	}
	return game.Action{}, "", false
}

// playOrFix（Level 3 Misplay Cost Principle）：我打出這張後，下一位手上壞掉的牌會看起來能打（他下一手就打錯，
// 輪到他之前沒人能修）：先給 Fix Clue，我的牌晚點打。沒有提示可修時，改打別張不會害他打錯的牌；
// 都不行就先不打（之後棄牌換回提示，讓別人修），回傳 false。
func (s *state) playOrFix(t *turn, slot int, why string) (game.Action, string, bool) {
	risky := s.nextMisplaysAfter(slot)
	if !s.knows(lvFixClue) || len(risky) == 0 {
		return game.Play(slot), why, true
	}
	if ev, ok := best(t.clues(s), func(e clueEval) bool {
		return e.kind == kindFix && !e.misleads &&
			slices.ContainsFunc(risky, func(y int) bool { return e.covers(e.target, y) })
	}); ok {
		return ev.act, "Fix Clue：我打出能打的牌後，下一位會把壞掉的牌當成能打而打錯，先修正", true
	}
	for _, id := range s.playOrder(s.me) {
		if sl := slices.Index(s.hands[s.me], id); sl != slot && s.ocmSkip(s.me, id) == 0 && len(s.nextMisplaysAfter(sl)) == 0 {
			return game.Play(sl), why + "（另一張會讓下一位把壞掉的牌當成能打，晚點再打）", true
		}
	}
	return game.Action{}, "", false
}

// stepUrgentSave：檢查隊友的 chop——下一位要棄牌而 chop 上是必須保留的牌（細節見 urgentSave）。
func (s *state) stepUrgentSave(t *turn) (game.Action, string, bool) {
	return s.urgentSave(t.clues(s), t.v.Hints, true)
}

// stepSarcasticDiscard（Level 3 The Sarcastic Discard）：我確定手上被拿到的牌和別人已被拿到的牌重複，棄掉它讓那人知道他有這張。
func (s *state) stepSarcasticDiscard(t *turn) (game.Action, string, bool) {
	if s.knows(lvSarcastic) {
		if slot := s.sarcasticSlot(t.v); slot >= 0 {
			return game.Discard(slot), "Sarcastic Discard：這張和別人已被提示的牌重複", true
		}
	}
	return game.Action{}, "", false
}

// stepFixMisplay（Level 3 Misplay Cost Principle）：用一個提示阻止一次打錯是值得的。
func (s *state) stepFixMisplay(t *turn) (game.Action, string, bool) {
	if s.knows(lvFixClue) {
		if ev, ok := best(t.clues(s), func(e clueEval) bool { return e.kind == kindFix && e.fixesNow > 0 && !e.misleads }); ok {
			return ev.act, "Fix Clue：阻止隊友打錯", true
		}
	}
	return game.Action{}, "", false
}

// stepPlay：打出確定能打的牌。但有一次讓多張牌能打、又不違反 Good Touch 的 play clue，而晚一步就會因為
// 別人先提示了其中某張的另一份而變得違反 Good Touch，或是只有我能給的 finesse 時，先給提示：
// 我的牌留著不會跑掉（除非別人已提示的牌正等著接我這張）。
func (s *state) stepPlay(t *turn) (game.Action, string, bool) {
	slot := s.bestPlay()
	if slot < 0 {
		return game.Action{}, "", false
	}
	if s.knows(lvFixClue) && len(s.nextMisplaysAfter(slot)) > 0 {
		a, why, ok := s.playOrFix(t, slot, "打出確定能打的牌")
		t.heldPlay = !ok
		return a, why, ok
	}
	if ev, ok := s.clueBeforePlay(t.clues(s), t.v, slot); ok {
		if s.onlyMyFinesse(ev) {
			return ev.act, "先給只有我能給的 finesse（自己確定能打的牌晚點打）", true
		}
		return ev.act, "先給讓多張牌能打的 play clue（晚一步就會因重複而違反 Good Touch），自己確定能打的牌晚點打", true
	}
	return game.Play(slot), "打出確定能打的牌", true
}

// stepPlayOrSaveClue：play clue 優先於 save clue（Chop Move 也算 save 的一種）。
func (s *state) stepPlayOrSaveClue(t *turn) (game.Action, string, bool) {
	evs, hints := t.clues(s), t.v.Hints
	for _, k := range []clueKind{kindPlay, kindSave} {
		ev, ok := best(evs, func(e clueEval) bool {
			if k == kindPlay && (e.kind == kindPlay || s.tempoCMNextPlays(e)) {
				return !s.starvesLockedNext(e, hints) && !s.exposesNextChop(e, hints) && !s.exposesLaterChop(e, hints)
			}
			return (e.kind == k || k == kindSave && s.cmSave(evs, e)) && !s.starvesLockedNext(e, hints)
		})
		if !ok {
			continue
		}
		if s.discardModulation(ev, hints) {
			// 有已知垃圾先棄它（使用者回報 20261027-151447 t21：白色已完成，AI-2 卻棄掉 chop 上的 Y4，不是手上的白牌）
			slot := s.trashSlot(false)
			if slot < 0 {
				slot = slices.Index(s.hands[s.me], s.chop(s.me))
			}
			return game.Discard(slot), "Discard Modulation：下一位的 chop 是差一張就能打的牌，我棄牌、讓他給這個提示", true
		}
		// 剛才相信下一位會先給提示而沒救他的 chop；若我這個提示正好用掉他能給的提示，就改成先救
		if s.takesNextsClue(ev, hints) {
			if a, why, ok := s.urgentSave(evs, hints, false); ok {
				return a, why + "（我要給的提示會用掉他唯一能給的提示）", true
			}
		}
		// 我用掉最後一個提示後，後面某位的 chop 就沒人能救了：那只能由我現在救（Check Team Chops）
		if p, ok := s.doomsLaterChop(ev, hints); ok {
			chop := s.chop(p)
			if sv, ok := best(evs, func(e clueEval) bool {
				return e.target == p && (e.focus == chop && (e.kind == kindPlay || e.kind == kindSave) || s.cmSave(evs, e))
			}); ok {
				return sv.act, "救後面玩家的 chop：我用掉最後一個提示的話，輪到他之前沒人能救", true
			}
		}
		if ev.kind == kindChopMove {
			if k == kindPlay {
				return ev.act, cmNames[ev.cmKind] + "：讓下一位下一手就打牌（其他 play clue 會讓他的 chop 落在必須保留的牌上）", true
			}
			return ev.act, cmNames[ev.cmKind] + "：保護 chop 上必須保留的牌", true
		}
		if ev.bluff {
			return ev.act, "Bluff：下一位會盲打出別張能打的牌", true
		}
		return ev.act, map[clueKind]string{kindPlay: "play clue", kindSave: "save clue"}[k], true
	}
	return game.Action{}, "", false
}

// stepFixGoodTouch（Level 3）：違反 Good Touch 的牌要儘早修正，不論會不會馬上被打錯。
// 但這個 Fix Clue 一起點到新的垃圾或重複牌時不給：接收者照 Good Touch 把它記成有用的牌（原文 Fix Clue 範例：
// 一起點到的藍牌記成 b2–b5），只是把一張壞掉的牌換成另一張，之後同樣可能被打錯。阻止眼前打錯的
// Fix Clue（stepFixMisplay、playOrFix）照給（Misplay Cost Principle）。使用者回報 20261109-103033：
// t17 AI-1 用紅色修使用者被記成 G2 / W2 的 R2（不會馬上打錯），一起點到 R1，大家記成 R3–R5；
// t27 AI-2 要打 R4 時，那張就會被當成 R5 打出，只好棄牌換提示。
func (s *state) stepFixGoodTouch(t *turn) (game.Action, string, bool) {
	if s.knows(lvFixClue) {
		if ev, ok := best(t.clues(s), func(e clueEval) bool { return e.kind == kindFix && e.fixes > 0 && !e.misleads && e.bad == 0 }); ok {
			return ev.act, "Fix Clue：修正違反 Good Touch 的牌", true
		}
	}
	return game.Action{}, "", false
}

// stepEarlyTrash：Early Game 手上有已被提示的已知垃圾時先棄它（不會結束 Early Game，還換回一個提示），先於 5 Stall。
func (s *state) stepEarlyTrash(t *turn) (game.Action, string, bool) {
	if !s.midGame && t.v.CanDiscard() {
		if slot := s.trashSlot(true); slot >= 0 {
			return game.Discard(slot), "棄已知沒用的牌（不會結束 Early Game，先於 5 Stall）", true
		}
	}
	return game.Action{}, "", false
}

// stepFiveStall（Level 2）：Early Game 沒有 play / save clue 可給時，用 5 Stall 代替棄牌，延長 Early Game。
func (s *state) stepFiveStall(t *turn) (game.Action, string, bool) {
	if !s.midGame && t.v.Hints >= fiveStallHints {
		evs := t.clues(s)
		if s.knows(lvStall) {
			// Level 9 5 Stalls Closest to Chop：必須 5 Stall 最靠近 chop 的那張 5
			d := -1
			for _, e := range evs {
				if x := s.stallDistance(e); e.kind == kindStall && (d < 0 || x < d) {
					d = x
				}
			}
			evs = slices.DeleteFunc(slices.Clone(evs), func(e clueEval) bool { return e.kind != kindStall || s.stallDistance(e) != d })
		}
		if ev, ok := best(evs, func(e clueEval) bool { return e.kind == kindStall }); ok {
			return ev.act, "5 Stall：Early Game 沒有其他提示可給，救下不在 chop 上的 5 代替棄牌", true
		}
	}
	return game.Action{}, "", false
}

// stepLastRoundGamble：牌堆已空的最後一輪，棄牌換不到新牌，閃電還夠時就賭一張最可能能打的被提示牌（非慣例，常識）。
func (s *state) stepLastRoundGamble(t *turn) (game.Action, string, bool) {
	if t.v.DeckSize == 0 && t.v.Strikes < game.MaxStrikes-1 {
		if slot := s.likelyPlay(0.5); slot >= 0 {
			return game.Play(slot), "最後一輪，打出最可能能打的牌", true
		}
	}
	return game.Action{}, "", false
}

// stepStallAtMaxHints：提示 8 個不能棄牌，只好給影響最小的提示。
func (s *state) stepStallAtMaxHints(t *turn) (game.Action, string, bool) {
	if t.v.Hints >= game.MaxHints {
		return s.stall(t.clues(s)), "提示滿 8，拖延提示", true
	}
	return game.Action{}, "", false
}

// stepEndgameBurn：終局時棄牌會讓滿分變得不可能，改給不會造成誤解的提示拖延（Level 8 Burning，所有等級都用）。
func (s *state) stepEndgameBurn(t *turn) (game.Action, string, bool) {
	if s.mustBurn(t.v) {
		if ev, ok := s.burnClue(t.clues(s)); ok {
			return ev.act, "終局拖延：棄牌會抽掉牌堆、來不及滿分", true
		}
	}
	return game.Action{}, "", false
}

func (s *state) stepDiscard(t *turn) (game.Action, string, bool) {
	a, why := s.discard(t.v, t.clues(s))
	if t.heldPlay && a.Type == game.ActDiscard {
		// 紀錄寫清楚為什麼不打確定能打的牌（使用者回報 20261109-103033 t27：理由只寫「棄牌」）
		why += "（不打確定能打的牌：打出後下一位會把壞掉的牌當成能打而打錯，又沒有提示可修，先換回提示讓人修）"
	}
	return a, why, true
}

// clueBeforePlay：見 stepPlay。
// Level 8 終局不這樣做：每個人剩下的回合有限，自己的回合拿來打牌，提示交給別人（挑戰題 5 Cards Left：
// Alice 給 finesse Bob r4 的紅色，就可能來不及打完之後抽到的 b5、w5）。
func (s *state) clueBeforePlay(evs []clueEval, v game.PlayerView, slot int) (clueEval, bool) {
	if v.Hints < 2 || s.endGame() {
		return clueEval{}, false
	}
	t, ok := s.myPoss(s.hands[s.me][slot]).single()
	if !ok {
		return clueEval{}, false
	}
	// 別人手上已被拿到的牌可能是接在我這張後面的：先打，免得他們等。只有我能給的 finesse 錯過就沒了，
	// 只在他確定那張就是接我這張的牌時才讓路（他還不確定的話，晚一輪打也不會讓他多等）
	nxt := identOf(t.color(), t.rank()+1)
	waits, surely := false, false
	for p, h := range s.hands {
		for _, id := range h {
			if p != s.me && t.rank() < game.MaxRank && s.gotten(id) && s.notes[id].poss.has(nxt) {
				waits = true
				if u, ok := s.notes[id].poss.single(); ok && u == nxt {
					surely = true
				}
			}
		}
	}
	return best(evs, func(e clueEval) bool {
		return e.kind == kindPlay && e.plays >= clueFirstCards && e.bad == 0 && !e.misleads &&
			(!waits && s.perishable(e) || !surely && s.onlyMyFinesse(e))
	})
}

// onlyMyFinesse：這個 play clue 要 finesse 某人，而且除了我以外沒有人能給（其他玩家都是接收者或要打連接牌的人，
// 看不到自己的牌）。原文 Level 20 The Occupied Play Clue 開頭的一般原則：手上有能打的牌時通常先打、讓別人給提示，
// 但只有自己能給的 finesse / prompt 這種有時效的提示，就先給、牌晚點打（例如 3 人局只有我看得到
// 「提示 Cathy 的 g2、Reverse Finesse Alice 的 g1」，打完牌後 Cathy 多半就直接提示 Alice 的 g1 了）。
func (s *state) onlyMyFinesse(e clueEval) bool {
	if !slices.ContainsFunc(e.plan, func(d dep) bool { return d.finesse }) {
		return false
	}
	for q := range s.n {
		if q != s.me && q != e.target && !slices.ContainsFunc(e.plan, func(d dep) bool { return d.player == q }) {
			return false
		}
	}
	return true
}

// perishable：這個提示點到的某張新牌，在第三人手上有沒被提示、現在就能打的同一張。
// 別人很可能先提示那張，之後這個提示就會點到重複的牌而違反 Good Touch（例如 Alice 有 r1、Cathy 有 r1 y1 b1：
// 不趁現在給 Cathy「1」，等別人給了 Alice 的 r1，就只能分別提示 y1、b1）。
func (s *state) perishable(e clueEval) bool {
	for _, id := range e.touched {
		if s.gotten(id) {
			continue
		}
		c := identOfCard(s.cards[id])
		if !s.playableNow(c) {
			continue
		}
		for q, h := range s.hands {
			if q == s.me || q == e.target {
				continue
			}
			for _, o := range h {
				if !s.gotten(o) && identOfCard(s.cards[o]) == c {
					return true
				}
			}
		}
	}
	return false
}

// 先給提示再打牌的門檻：提示至少讓這麼多張牌依序打出。
var clueFirstCards = 2

// stall：不能棄牌時，依序選 tempo clue（讓對方知道能打）、不違反 Good Touch 的提示、影響最小的提示。
func (s *state) stall(evs []clueEval) game.Action {
	a, _ := s.stallTier(evs)
	return a
}

// stallTier 同 stall，另外回傳選中提示的等級（≤ 2 是會誤導或讓人打錯的提示）。
func (s *state) stallTier(evs []clueEval) (game.Action, int) {
	tier := func(e clueEval) int {
		switch {
		case e.danger && e.costly:
			return 0 // 他會立刻打錯一張還需要的牌（例如 Level 2 起被當成 self-finesse 而盲打）
		case e.danger:
			return 1 // 會打錯，但打掉的是沒用的牌
		case e.misleads, e.kind == kindChopMove && e.cmWaste > 0:
			// Chop Move 了沒用的牌：他永遠不會棄那些牌，手牌被塞住，之後只能拖延或棄可能有用的牌
			return 2
		case e.kind == kindTempo && e.knowsPlay:
			return 7
		case e.understood && e.bad == 0:
			return 6
		case e.kind == kindTempo:
			return 5
		case e.understood:
			return 4
		}
		return 3
	}
	// 同級時的優先順序：數字「5」的 5 Stall（Stall Table 優先度 2）> 其他只是救下來的提示（Locked Hand Save / 8 Clue Save，
	// 優先度 4，也是 kindStall）> 其他
	prec := func(e clueEval) int {
		switch {
		case e.kind == kindStall && e.act.Hint.Kind == game.HintRank && e.act.Hint.Rank == 5:
			return 2
		case e.kind == kindStall:
			return 1
		}
		return 0
	}
	var b clueEval
	bt := -1
	for _, e := range evs {
		// 同一級時：違反 Good Touch 少的優先，再來是 5 Stall（Level 9 Stall Table 最先列的拖延；使用者回報 20261110-122845 t22：
		// 鎖手的 AI-1 用「3」點 AI-3 chop 上的 G3，而不是 5 Stall 他的 R5。改成一律比分數時 2 人局 -0.05–0.11）。
		// 8 Clue Save 也算 kindStall，要排在「5」的 5 Stall 後面（使用者回報 20261210-114831 t28：提示滿 8，
		// AI-3 用紅色 8 Clue Save 使用者 slot 3 的 R5，而不是用「5」5 Stall slot 2、3 的 Y5、R5）
		if t := tier(e); t > bt || (t == bt && (e.bad < b.bad || e.bad == b.bad && prec(e) > prec(b))) {
			b, bt = e, t
		}
	}
	return b.act, bt
}

// trashSlot 回傳我手上已知沒用的牌（由右而左找第一張）；clued 為 true 時只找已被拿到的牌
// （沒被提示的牌就算我推得出是垃圾，別人看來也是棄掉不明的牌，會結束 Early Game）。沒有則回傳 -1。
func (s *state) trashSlot(clued bool) int {
	hand := s.hands[s.me]
	// Level 7：大家都知道沒用的已提示牌要先棄，否則棄別張（chop）會被當成 Scream Discard（With Known-Trash）
	if s.knows(lvScream) {
		if slot := s.myTrashSlot(); slot >= 0 {
			return slot
		}
	}
	for slot := len(hand) - 1; slot >= 0; slot-- {
		if s.knownTrash(hand[slot]) && (!clued || s.gotten(hand[slot])) {
			return slot
		}
	}
	return -1
}

// discard：先棄已知沒用的牌，再棄 chop；手牌全被提示（鎖手）時給個提示，
// 真的不行才棄最不可能是 critical 的那張。回傳行動與理由。
func (s *state) discard(v game.PlayerView, evs []clueEval) (game.Action, string) {
	hand := s.hands[s.me]
	if a, why, ok := s.positionalMove(v); ok {
		return a, why
	}
	// Level 14 Trash Order Chop Move：反正要棄已知垃圾，跳過幾張就能保護後面某位 chop 上必須保留的牌
	if slot, _ := s.trashOrderChopMove(-1); slot >= 0 {
		return game.Discard(slot), tocmWhy
	}
	if slot := s.trashSlot(false); slot >= 0 {
		return game.Discard(slot), "棄已知沒用的牌"
	}
	if chop := s.chop(s.me); chop >= 0 {
		// Level 9 Double Discard Avoidance：上一位剛棄掉的牌只剩一張、可能就在我的 chop 上，不棄 chop，改給提示
		// （拖延提示也可以：5 Stall、Tempo Clue、補資訊）。只有會誤導或讓人打錯的提示時照樣棄牌
		// 只剩 1 個提示時照樣棄牌（AI 的判斷，原文沒有：用掉最後一個提示，下一位就被迫棄牌）——但下一位有確定能打的牌、
		// 或有已知垃圾可棄時，他不會被迫棄 chop，照樣拖延（使用者回報 20261120-174355 t15：AI-1 剛棄掉 B4，AI-2 的 chop
		// 是最後的 B4，下一位 AI-3 有大家都知道能打的 Y2，AI-2 卻因為只剩 1 個提示就棄掉它）
		if (v.Hints >= 2 || v.Hints == 1 && s.keepsChop((s.me+1)%s.n)) && s.myDDA() {
			allowed := slices.DeleteFunc(slices.Clone(evs), func(e clueEval) bool { return e.kind != kindStall && e.kind != kindTempo })
			if a, tier := s.stallTier(allowed); tier > 2 {
				return a, "Double Discard Avoidance：上一位棄掉的牌只剩一張，可能就在我的 chop 上，給拖延提示"
			}
			// Stall Table 嚴重度 2 也允許 Hard Burn（重新點已提示的牌、不給新資訊，通常是 5）：沒有別的拖延提示時用它
			// （使用者回報 20261117-152811 t20：AI-2 剛棄掉 Y4，AI-3 的 chop 可能是最後的 Y4，唯一的拖延提示是用「5」
			// 重新點使用者已被救下的 G5，以前一律不給不帶新資訊的提示，AI-3 就棄掉了最後的 Y4）。
			// 只在 3 人以上（AI 的判斷，原文沒限人數）：2 人局對方剛棄完牌、多半仍沒事可做，燒掉一個提示只是把問題延後，
			// 3000 局 2 人局 -0.03–0.12（Rainbow 最多）；限制成「還有 3 個以上提示」結果完全相同，問題不在提示少的時候
			restore := s.saveSim()
			s.retouch = true
			var retouch []clueEval
			if s.n >= 3 {
				retouch = slices.DeleteFunc(s.allClues(), func(e clueEval) bool { return e.kind != kindStall && e.kind != kindTempo })
			}
			restore()
			if a, tier := s.stallTier(retouch); tier > 2 {
				return a, "Double Discard Avoidance：上一位棄掉的牌只剩一張，可能就在我的 chop 上，重新點已提示的牌拖延（Hard Burn）"
			}
		}
		return game.Discard(slices.Index(hand, chop)), "棄牌"
	}
	bestSlot, bestRisk := s.lockedDiscard()
	// Level 9 The Anxiety Play：鎖手又提示 0 個——隊友刻意讓我停在 0 個提示，表示我有一張牌能打
	if s.knows(lvStall) && v.Hints == 0 && s.publicChop(s.me, nil) < 0 {
		if slot := s.anxietySlot(s.me); slot >= 0 {
			return game.Play(slot), "Anxiety Play：鎖手、提示 0 個，打出最可能能打的牌"
		}
	}
	if len(evs) > 0 {
		if a, tier := s.stallTier(evs); tier > 2 {
			return a, "鎖手，給提示"
		}
		// 沒有一般的拖延提示可給，而要棄的牌很可能是 critical（≥ 70%）時，「不給新資訊」的提示（重新點已提示的牌：
		// Tempo Clue、5 Stall 等拖延）也可以給——鎖手的人不能棄牌，接收者不會當成 Stop Clue（findFix）。否則照舊棄牌
		// 換回提示：一律改給這種提示時 2 人局 -0.1–0.55（白白花掉提示），門檻 50% 時 Black 2 人局仍 -0.15，70% 起持平。
		// 使用者回報 20261029-101614 t29：AI-1 鎖手，重新點 AI-2 的 R2 就是 Tempo Clue，卻棄了 W5
		if bestRisk >= 0.7 {
			restore := s.saveSim()
			s.retouch = true
			retouch := s.allClues()
			restore()
			if a, tier := s.stallTier(retouch); tier > 2 {
				return a, "鎖手，給提示（重新點已提示的牌拖延）"
			}
		}
	}
	return game.Discard(bestSlot), "鎖手棄牌"
}

// lockedDiscard：鎖手時最不可能是 critical 的牌（由右而左找）與它是 critical 的機率。
func (s *state) lockedDiscard() (int, float64) {
	hand := s.hands[s.me]
	bestSlot, bestRisk := len(hand)-1, 2.0
	for slot := len(hand) - 1; slot >= 0; slot-- {
		p := s.myPoss(hand[slot]).list()
		crit := 0
		for _, i := range p {
			if s.critical(i) {
				crit++
			}
		}
		if risk := float64(crit) / float64(max(len(p), 1)); risk < bestRisk {
			bestSlot, bestRisk = slot, risk
		}
	}
	return bestSlot, bestRisk
}
