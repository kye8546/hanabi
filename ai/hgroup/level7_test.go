package hgroup

import (
	"testing"

	"hanabi/game"
)

// Level 7（Emergency Discards）的範例情境，取自 H-Group 原文 level-7.mdx 與 Level 7 挑戰題。
// 座位 0 = Alice、1 = Bob、2 = Cathy；手牌字串由左（slot 1）到右（chop）。原文是 4 張手牌，這裡 3 人局是 5 張。

// known 讓每個 bot 把座位 p 第 slot 張牌記成之前就被提示過、提示本身就確定是 c（大家都知道的牌）。
func known(t *testing.T, g *game.Game, bots []*Bot, p, slot int, c string) {
	t.Helper()
	preClued(t, g, bots, p, slot, idents(t, c))
}

func TestL7AliceIsForgetful(t *testing.T) {
	// 挑戰題 Alice is Forgetful：所有 2 都已打出、提示 0 個，Alice 有大家都知道的 r3 卻棄掉 chop：Scream Discard。
	// Bob 把 chop（slot 5）記成 Chop Moved，這一手不能棄牌、必須給提示
	for _, lv := range []int{6, 7} {
		g, bots := scenarioAt(t, lv, "r2 y2 g2 b2 w2", "r3 g4 b4 w4 y4", "y4 g4 b4 w4 r5", "y1 b1 w1 r1 g1")
		g.Hints = 0
		known(t, g, bots, 0, 0, "r3")
		force(t, g, game.Discard(4))
		chop := g.Hands[1][4].Card.ID
		a := step(t, g, bots)
		if got := a.Type == game.ActHint; got != (lv >= 7) {
			t.Errorf("Lv%d：Bob 給提示 = %v（%+v）", lv, got, a)
		}
		bots[1].s.sync(g.View(1))
		bots[2].Act(g.View(2))
		for _, p := range []int{1, 2} {
			if got := bots[p].s.notes[chop].cm; got != (lv >= 7) {
				t.Errorf("Lv%d：座位 %d 把 Bob 的 chop 記成 Chop Moved = %v", lv, p, got)
			}
		}
	}
}

func TestL7AliceLovesGarbage(t *testing.T) {
	// 挑戰題 Alice Loves Garbage：提示 0 個，Alice 有大家都知道沒用的 y2，卻棄 chop：Scream Discard（With Known-Trash）
	g, bots := scenarioAt(t, 7, "r2 y2 g2 b2 w2", "y2 g4 b4 w4 y4", "y4 g4 b4 w4 r5", "y1 b1 w1 r1 g1")
	g.Hints = 0
	known(t, g, bots, 0, 0, "y2")
	force(t, g, game.Discard(4))
	chop := g.Hands[1][4].Card.ID
	if a := step(t, g, bots); a.Type != game.ActHint {
		t.Errorf("Bob 應給提示，卻做了 %+v", a)
	}
	bots[1].s.sync(g.View(1))
	if !bots[1].s.notes[chop].cm {
		t.Error("Bob 的 chop 應被 Chop Move")
	}
}

func TestL7AliceScreams(t *testing.T) {
	// Alice 這邊：提示 0 個，Bob 沒牌可打、chop 是 r5（critical）：Alice 不打 r3，改棄 chop（Scream Discard）
	for _, lv := range []int{6, 7} {
		g, bots := scenarioAt(t, lv, "r2 y2 g2 b2 w2", "r3 g4 b4 w4 y4", "y4 g4 b4 w4 r5", "y1 b1 w1 r1 g1")
		g.Hints = 0
		known(t, g, bots, 0, 0, "r3")
		a := step(t, g, bots)
		want := game.Play(0)
		if lv >= 7 {
			want = game.Discard(4)
		}
		if a != want {
			t.Errorf("Lv%d：Alice 應 %+v，卻做了 %+v", lv, want, a)
		}
	}
}

func TestL7AnotherScreamDiscard(t *testing.T) {
	// 挑戰題 Another Scream Discard：Bob 的 chop 是 g4（差一張就能打），不能用 Scream Discard 救，Alice 照常打出 r3
	g, bots := scenarioAt(t, 7, "r2 y2 g2 b2 w2", "r3 g4 b4 w4 y4", "y4 b4 w4 y3 g4", "y1 b1 w1 r1 g1")
	g.Hints = 0
	known(t, g, bots, 0, 0, "r3")
	if a := step(t, g, bots); a != game.Play(0) {
		t.Errorf("Alice 應打出 r3，卻做了 %+v", a)
	}
}

func TestL7ScreamingIntoTheVoid(t *testing.T) {
	// 挑戰題 Screaming into the Void：Bob 有大家都知道的 y3 可打，chop 上的 w5 這一手不會被棄，Alice 照常打出 g3
	g, bots := scenarioAt(t, 7, "r2 y2 g2 b2 w2", "g3 g4 b4 w4 y4", "y3 r2 b4 w4 w5", "y1 b1 w1 r1 g1")
	g.Hints = 0
	known(t, g, bots, 0, 0, "g3")
	known(t, g, bots, 1, 0, "y3")
	if a := step(t, g, bots); a != game.Play(0) {
		t.Errorf("Alice 應打出 g3，卻做了 %+v", a)
	}
}

func TestL7TheSilentScream(t *testing.T) {
	// 挑戰題 The Silent Scream：提示 2 個，Alice 有大家都知道的 g3 與沒用的 y1，她棄掉 y1：Shout Discard。
	// Bob 把 chop（b4）記成 Chop Moved，這一手必須給提示
	g, bots := scenarioAt(t, 7, "y1 g2 b2", "y1 g3 r4 w4 y4", "y4 g4 r3 w4 b4", "y1 b1 w1 r1 g1")
	g.Hints = 2
	known(t, g, bots, 0, 0, "y1")
	known(t, g, bots, 0, 1, "g3")
	force(t, g, game.Discard(0))
	chop := g.Hands[1][4].Card.ID
	if a := step(t, g, bots); a.Type != game.ActHint {
		t.Errorf("Bob 應給提示，卻做了 %+v", a)
	}
	bots[1].s.sync(g.View(1))
	if !bots[1].s.notes[chop].cm {
		t.Error("Bob 的 chop 應被 Chop Move")
	}
}

func TestL7TooFewClues(t *testing.T) {
	// 挑戰題 Too Few Clues：提示 0 個，Alice 有大家都知道的 b3，Cathy 的 chop 是 w5。Alice 打出 b3 的話 Bob 沒提示可給，
	// Cathy 可能棄掉 w5：Alice 棄牌（Generation Discard），Bob 用這個提示救 Cathy 的 w5，不 Chop Move 自己的 chop
	g, bots := scenarioAt(t, 7, "r2 y2 g2 b2 w2", "b3 g4 b4 w4 y4", "y4 g4 r4 w4 g1", "y1 b1 w1 r1 w5")
	g.Hints = 0
	known(t, g, bots, 0, 0, "b3")
	if a := step(t, g, bots); a.Type != game.ActDiscard {
		t.Fatalf("Alice 應棄牌（Generation Discard），卻做了 %+v", a)
	}
	chop := g.Hands[1][4].Card.ID
	a := step(t, g, bots)
	if a.Type != game.ActHint || a.Target != 2 {
		t.Fatalf("Bob 應提示 Cathy，卻做了 %+v", a)
	}
	if !g.Hands[2][4].Know.Clued {
		t.Error("Bob 的提示應點到 Cathy chop 上的 w5")
	}
	bots[1].s.sync(g.View(1))
	bots[2].Act(g.View(2))
	for _, p := range []int{0, 1, 2} {
		if bots[p].s.notes[chop].cm {
			t.Errorf("座位 %d 不應把 Bob 的 chop 記成 Chop Moved（Generation Discard）", p)
		}
	}
}

func TestL7BobIsForgetful(t *testing.T) {
	// 挑戰題 Bob is Forgetful：Alice 用最後一個提示給 Cathy「4」，看起來是 finesse Bob 的 r3。Bob 沒盲打、改棄 chop：
	// 他沒打的是 finesse 的盲打牌，Cathy 的 finesse position 也可能是 r3（Ambiguous Finesse），不是 Scream Discard。
	// Cathy 不 Chop Move，盲打自己的 finesse position
	g, bots := scenarioAt(t, 7, "r2 y2 g2 b2 w2", "y1 g4 b4 w4 y4", "r3 g4 b4 w4 g1", "r3 b1 w1 r4 g1")
	g.Hints = 1
	force(t, g, game.HintRankTo(2, 4))
	force(t, g, game.Discard(4))
	chop := g.Hands[2][4].Card.ID
	if a := step(t, g, bots); a != game.Play(0) {
		t.Errorf("Cathy 應盲打 finesse position 的 r3，卻做了 %+v", a)
	}
	if bots[2].s.notes[chop].cm {
		t.Error("不是 Scream Discard，Cathy 的 chop 不應被 Chop Move")
	}
}

func TestL7ShouldThisBlindPlay(t *testing.T) {
	// 挑戰題 Should this Blind-Play?：r3、y5、g3、b3、w5 已打出，Alice 有一張很久以前被 Chop Move、帶有「不是 5」資訊的牌：
	// 它有用的話只可能是 r4 / g4 / b4（都能打），也不可能是 critical。終局、提示不多、0 個閃電時賭它；2 個閃電時絕不
	for _, strikes := range []int{0, 2} {
		g, bots := scenarioAt(t, 7, "r3 y5 g3 b3 w5", "r1 y1 y2 g1 b1", "y1 y3 g1 b2 w1", "y4 w2 w3 b1 r2")
		g.Hints, g.Strikes = 1, strikes
		g.Deck = g.Deck[:5]
		id := g.Hands[0][2].Card.ID
		g.Hands[0][2].Know.Ranks &^= 1 << (game.MaxRank - 1)
		for i, b := range bots {
			b.s = newState(g.View(i), b.level)
			b.s.sync(g.View(i))
			n := b.s.notes[id]
			n.cm = true
			n.explicit &^= rankSet(5)
			n.poss &^= rankSet(5)
		}
		a := bots[0].Act(g.View(0))
		if got := a == game.Play(2); got != (strikes == 0) {
			t.Errorf("%d 個閃電：Alice 盲打 Chop Moved 的牌 = %v（%+v）", strikes, got, a)
		}
	}
}

func TestL7NoScreamWhenPlayingFiveRefillsClue(t *testing.T) {
	// 使用者回報 20261021-165112 t36：提示 0 個，AI-2 有大家都知道的 B5，使用者 chop 上是 Y5、沒牌可打。
	// 打出 B5 會回收一個提示，使用者就能給 AI-1 的 G5 明顯的 play clue、不會棄 Y5：Scream Discard 不是最後手段，照常打出 B5
	g, bots := replayCodes(t, 3, 1792572672139425000, 7, "h12 p1 h1B h15 p3 h1G h22 p1 p1 h24 p4 h1G h2Y p2 p5 d5 p2 p2 h1G p1 d5 h1B p1 d4 h2W d5 p2 d5 h02 h04 p3 p3 d4 p2 h2B")
	if a := step(t, g, bots); a != game.Play(2) {
		t.Errorf("AI-2 應打出 B5（slot 3），卻做了 %+v", a)
	}
}

func TestL7NoGenerationDiscardWhenMyPlayUnlocksP3(t *testing.T) {
	// 使用者回報 20261027-180616 t17：提示 0 個，使用者 chop 上是要救的 B2，但使用者被「3」點到的 R3 正等 AI-1 的 R2。
	// AI-1 打出 R2 使用者就有牌可打、不會棄 chop，不該棄牌換提示（Generation Discard）
	g, bots := replayCodes(t, 3, 1793095576875774000, 8, "h11 p2 h0G h21 p2 p5 p5 h2G p3 h12 p3 h03 h2Y p1 p3 h25")
	if a := step(t, g, bots); a != game.Play(3) {
		t.Errorf("AI-1 應打出 slot 4 的 R2，卻做了 %+v（%s）", a, bots[1].Why())
	}
}

func TestScreamWithPlayableRevealedBySarcasticDiscard(t *testing.T) {
	// 使用者回報 20261116-101342 t36：提示 0 個，使用者 chop 上是 critical 的 K2。t34 AI-1 Sarcastic Discard 了 G4，
	// 大家都知道 AI-3 被綠色點到的牌是 G4（能打）；以前只看提示本身「G4 或 G5」，AI-3 棄 chop 不會被讀成 Scream。
	// 後來（20261202-124557 t44 的修正）AI-3 看得出使用者知道自己被「4」點到的是重複的 B4（K4 在 AI-2 手上、AI-2 的 B4 已被提示），
	// 他會棄那張、不會棄 K2，AI-3 不必 Scream，直接打出 G4；這裡另外檢查 AI-3 棄 chop 時大家照 Scream 讀
	codes := "h31 h0G h15 p4 p4 d4 h1W p2 h2W p1 p1 d4 d4 h0W d4 h2G p4 h3G p4 p4 h2Y d3 p1 h1Y h24 p2 p1 h1R d4 p1 h0W h14 p1 d1 h04"
	g, bots := replayCodesVariant(t, 4, game.BlackSix, 1794795222378592000, 11, codes)
	if a := bots[3].Act(g.View(3)); a != game.Play(2) {
		t.Fatalf("AI-3 該打出 G4（位置 3），卻做了 %+v（%s）", a, bots[3].Why())
	}
	k2 := g.Hands[0][2].Card.ID
	if _, err := g.Apply(game.Discard(3)); err != nil {
		t.Fatal(err)
	}
	// 使用者被叫到，這一手不棄牌、給提示；他行動後 K2 被 Chop Move
	if a := step(t, g, bots); a.Type != game.ActHint {
		t.Fatalf("被 Scream 叫到的座位 0 該給提示，卻做了 %+v（%s）", a, bots[0].Why())
	}
	for p, b := range bots {
		b.Act(g.View(p)) // 讓每個 AI 處理到這一手
		if n, ok := b.s.note(k2); !ok || !n.cm {
			t.Errorf("P%d 沒把使用者的 K2 記成被 Chop Move", p)
		}
	}
}

func TestL7GenerationDiscardNoChopMoveWhateverTheReply(t *testing.T) {
	// 使用者回報 20261120-150449（Black，4 人局）：t16 提示 0 個，AI-3 棄牌換提示（Generation Discard），讓使用者救 AI-1 chop 上
	// 唯一看得到的 R1；t17 使用者用「2」點 AI-2 的 R2、finesse AI-1 的 R1（沒點到 AI-1 的 chop）。原文：「It is not a Scream Discard
	// if the next player has to generate a clue for cluing the next player after that」——是 Generation Discard 就不 Chop Move
	// 使用者的 chop（slot 3 的 W5）；以前照回應判斷，把它當成 Scream，t23 白色的焦點就成了 slot 2
	const codes = "h11 p3 h1Y h2B h32 p1 p2 h12 h3W p3 h03 p2 h15 d1 h0G d1 h22"
	g, bots := replayCodesVariant(t, 4, game.BlackSix, 1795158289341202000, 12, codes)
	w5 := g.Hands[0][2].Card
	if w5.Color != game.White || w5.Rank != 5 {
		t.Fatalf("布置錯誤：使用者 slot 3 應是 W5，卻是 %+v", w5)
	}
	for p := 1; p < 4; p++ {
		bots[p].Observe(g.View(p))
		if bots[p].s.notes[w5.ID].cm {
			t.Errorf("AI-%d 不該把使用者 slot 3 的 W5 記成被 Chop Move（Generation Discard 不是 Scream）", p)
		}
	}
}

func TestL7NoLastClueWhenNextWouldScream(t *testing.T) {
	// 使用者回報 20261124-171446 t14：使用者綠色點 AI-2 的 G4（Layered Reverse Finesse AI-3 的 B1 → G3），AI-3 的 chop 是 B5。
	// AI-2 分不出綠色是 G3 還是 G4、不知道 AI-3 會盲打；AI-1 用掉最後一個提示的話，AI-2 會 Scream 棄掉自己的 chop。
	// AI-1 改救 B5，不給使用者不急的「4」
	codes := "h3R p1 h01 p3 p2 h22 h05 h2W p1 h32 p2 p3 h2G"
	g, bots := replayCodes(t, 4, 1795511686044314000, 13, codes)
	a := bots[1].Act(g.View(1))
	if a.Type != game.ActHint || a.Target != 3 || !a.Hint.Matches(g.Hands[3][3].Card) {
		t.Fatalf("AI-1 該救 AI-3 chop 上的 B5，卻 %v（%s）", a, bots[1].Why())
	}
	// 照原紀錄 AI-2 Scream 後，AI-3 確定要盲打 B1：照樣盲打，B5 照樣被 Chop Move（使用者的判斷：must give a clue 是為了不棄 chop）
	g, bots = replayCodes(t, 4, 1795511686044314000, 13, codes+" h04 d3")
	b5 := g.Hands[3][3].Card.ID
	a = bots[3].Act(g.View(3))
	if c := g.Hands[3][a.Slot].Card; a.Type != game.ActPlay || c.Color != game.Blue || c.Rank != 1 {
		t.Fatalf("AI-3 該盲打 B1，卻 %v（%s）", a, bots[3].Why())
	}
	force(t, g, a)
	for p := range 4 {
		bots[p].Act(g.View(p))
		if !bots[p].s.notes[b5].cm {
			t.Errorf("座位 %d 沒把 AI-3 的 B5 記成被 Chop Move", p)
		}
	}
}

func TestL7NoGenerationDiscardWhenPlayGivesObviousClue(t *testing.T) {
	// 使用者回報 20261125-142541 t22：提示 0 個，AI-1 確定有 G1，AI-3 chop 上是能打的 Y3、AI-2 沒事可做。AI-1 打出 G1 後
	// 使用者的 G2 就能打，AI-2 棄牌換來的提示到 AI-3 手上時，他有明顯的綠色可給、不會棄 chop（原文：「If player 3 has
	// something else to do (like play a card or give some obvious clue), then player 1 should just play」）。
	// 以前照打出前的煙火判斷，以為 AI-3 沒事可做，棄牌換提示（Generation Discard）
	codes := "h11 p3 h1R h05 h14 p4 h31 p3 h1W p2 p1 p2 h24 p3 p2 h0Y p2 p4 p2 d4 h11"
	g, bots := replayCodes(t, 4, 1795587941600600000, 13, codes)
	a := bots[1].Act(g.View(1))
	if c := g.Hands[1][a.Slot].Card; a.Type != game.ActPlay || c.Color != game.Green || c.Rank != 1 {
		t.Fatalf("AI-1 該打出 G1，卻 %v（%s）", a, bots[1].Why())
	}
}

func TestL7ScreamWithPresumedPlay(t *testing.T) {
	// 使用者回報 20261126-162106 t23：t20 紅色點 AI-2 的新牌（R1–R3 已打出，提示本身是「R4 或 R5」），使用者、AI-1 都輪過、
	// 沒人盲打，大家都知道是 R4。提示 0 個、AI-3 的 chop 是 Y5：AI-2 該 Scream Discard，AI-3 讀成 Scream、不棄 Y5
	codes := "h1B p2 h0Y p1 h3G p1 h0W p2 p3 h03 h1R h1Y p2 p1 h1R p1 p4 p3 d4 h2R p3 p3"
	g, bots := replayCodes(t, 4, 1795681266169051000, 13, codes)
	a := bots[2].Act(g.View(2))
	if a.Type != game.ActDiscard {
		t.Fatalf("AI-2 該 Scream Discard（%s）", bots[2].Why())
	}
	if _, err := g.Apply(a); err != nil {
		t.Fatal(err)
	}
	b := bots[3].Act(g.View(3))
	if b.Type == game.ActDiscard {
		t.Fatalf("AI-3 被 Scream 叫到，不該棄牌（%s）", bots[3].Why())
	}
	y5 := g.Hands[3][3].Card.ID
	if _, err := g.Apply(b); err != nil {
		t.Fatal(err)
	}
	bots[0].Act(g.View(0))
	if !bots[0].s.notes[y5].cm {
		t.Fatalf("AI-3 chop 上的 Y5 該被 Chop Move")
	}
}

// 使用者回報 20261201-172037 t50：使用者白色點 AI-3 的 W5，AI-1 的 W3 是 prompt、AI-2 的 W4 是 finesse，提示 0 個，
// AI-3 chop 上是 K4。AI-1 打出 W3 後 AI-2 盲打 W4、AI-3 打 W5，不會棄 chop，不必 Generation Discard。
func TestL7NoGenerationWhenChainReachesP3(t *testing.T) {
	g, bots := replayCodesVariant(t, 4, game.BlackSix, 1796116837562058000, 13, "h1G h01 p1 h24 p1 p4 h11 h2G p2 p2 p1 h1B h3B p3 p4 h1W h35 p2 d4 p4 h25 p4 d3 h13 d4 p1 d3 h1B h3R p3 p1 p2 d4 p4 h0K p2 p2 h0Y p4 h2Y p1 p1 p2 d2 h35 d4 h1W d1 h3W")
	a := bots[1].Act(g.View(1))
	if c := g.Hands[1][a.Slot].Card; a.Type != game.ActPlay || c.Color != game.White || c.Rank != 3 {
		t.Fatalf("AI-1 該打出 W3，卻 %v（%s）", a, bots[1].Why())
	}
}

// 使用者回報 20261202-100149 t26：AI-3 chop 上是 critical 的 R4，被綠色點在 chop 上的 G3 大家都知道能打（綠色在 chop 上沒有
// save 讀法；使用者被「3」點到的 K3 提示資訊上也可能是 G3，但 AI-3 看得到它、其他人看得到 G3），AI-3 有事可做，
// 提示 0 個時 AI-1 棄 chop 是 Scream Discard，不是 Generation Discard：AI-2 不提示 AI-3，他 chop 上的 K4 被 Chop Move。
func TestL7ScreamWhenP3ChopClueKnownPlayable(t *testing.T) {
	codes := "h31 h3W h1G p4 h2B p4 p4 p3 h3Y p1 h03 p1 h1K p1 h32 p4 p2 p1 d4 h15 d4 h3G d4 p3 h1B d1"
	g, bots := replayCodesVariant(t, 4, game.BlackSix, 1796176909061185000, 13, codes)
	a := bots[2].Act(g.View(2))
	if a.Type != game.ActHint || a.Target == 3 {
		t.Fatalf("AI-2 被 Scream 叫到，該給提示、不提示 AI-3，卻 %v（%s）", a, bots[2].Why())
	}
	g, bots = replayCodesVariant(t, 4, game.BlackSix, 1796176909061185000, 13, codes+" h14")
	for p := 1; p < 4; p++ {
		bots[p].Observe(g.View(p))
		if !bots[p].s.notes[14].cm {
			t.Errorf("P%d 沒把 AI-2 chop 上的 K4 記成被 Chop Move", p)
		}
	}
}

// 使用者回報 20261211-120052 t26：t1 藍色點到 AI-1 的 B1 和另一張藍牌，t20 AI-3 再用藍色點那張（Tempo Clue）、finesse 使用者的 B2，
// t21 使用者盲打出 B2，之後大家都輪過沒再盲打——大家都知道 AI-1 的藍牌是 B3。提示 0 個、AI-2 的 chop 是 Y5，他沒牌可打，
// AI-1 該 Scream Discard，AI-2 給提示、大家把 Y5 記成被 Chop Move。以前 Tempo Clue 的焦點、焦點接在盲打出的連接牌後面都不算大家知道。
func TestL7ScreamWithTempoFinesseResolved(t *testing.T) {
	const seed = 1796961652450986000
	codes := "h1B p4 h01 h1R p3 h3Y h3G p4 p4 h2G h1W p4 p3 p2 p1 h05 d3 p4 d4 h1B p1 h2R p2 d3 h2W"
	g, bots := replayCodesVariant(t, 4, game.NoVariant, seed, 14, codes)
	a := bots[1].Act(g.View(1))
	if a.Type != game.ActDiscard || g.Hands[1][a.Slot].Card.ID != bots[1].s.chop(1) {
		t.Fatalf("AI-1 該棄 chop（Scream Discard），卻 %v（%s）", a, bots[1].Why())
	}
	g, bots = replayCodesVariant(t, 4, game.NoVariant, seed, 14, codes+" d3")
	y5 := g.Hands[2][3].Card.ID
	if a := bots[2].Act(g.View(2)); a.Type != game.ActHint {
		t.Fatalf("AI-2 被 Scream 叫到，該給提示，卻 %v（%s）", a, bots[2].Why())
	}
	g, bots = replayCodesVariant(t, 4, game.NoVariant, seed, 14, codes+" d3 h14")
	for p := range 4 {
		bots[p].Observe(g.View(p))
		if !bots[p].s.notes[y5].cm {
			t.Errorf("P%d 沒把 AI-2 chop 上的 Y5 記成被 Chop Move", p)
		}
	}
}
