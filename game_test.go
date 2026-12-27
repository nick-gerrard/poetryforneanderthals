package main

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"testing"
)

func testRNG(seed uint64) *rand.Rand {
	return rand.New(rand.NewPCG(seed, seed+1))
}

// fourPlayerState returns a State with 2 on Rock (p1, p3) and 2 on Tusk (p2, p4).
func fourPlayerState(t *testing.T) (*State, *Player, *Player, *Player, *Player) {
	t.Helper()
	s := NewState()
	for _, pair := range [][2]string{{"id1", "Ann"}, {"id2", "Bob"}, {"id3", "Cat"}, {"id4", "Dan"}} {
		if err := s.Join(pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
	}
	return s, s.player("id1"), s.player("id2"), s.player("id3"), s.player("id4")
}

func startIntoTurn(t *testing.T, s *State, rng *rand.Rand, nowMs int64) (bard, mate, opp *Player) {
	t.Helper()
	if err := s.StartGame(rng); err != nil {
		t.Fatal(err)
	}
	cur := s.CurrentTurn()
	bard = s.byNum(cur.BardNum)
	for _, p := range s.Players {
		if p.Team == cur.Team && p != bard {
			mate = p
		}
		if p.Team != cur.Team {
			opp = p
		}
	}
	if err := s.StartTurn(bard, cur.Number, rng, nowMs); err != nil {
		t.Fatal(err)
	}
	return bard, mate, opp
}

func TestScoringForEachAction(t *testing.T) {
	rng := testRNG(42)
	s, _, _, _, _ := fourPlayerState(t)
	bard, _, opp := startIntoTurn(t, s, rng, 1000)
	cur := s.CurrentTurn()

	// Hard = +3
	card0 := cur.ActiveCard
	if err := s.ScoreHard(bard, cur.Number, 0, rng); err != nil {
		t.Fatal(err)
	}
	if s.LastEvent.Kind != EventHard || s.LastEvent.Points != 3 || s.LastEvent.Easy != card0.Easy || s.LastEvent.Hard != card0.Hard {
		t.Fatalf("unexpected hard event: %+v", s.LastEvent)
	}

	// Easy (stays on same card, omits Hard from LastEvent) then Next = bank +1
	card1 := cur.ActiveCard
	if err := s.MarkEasy(bard, cur.Number, 1); err != nil {
		t.Fatal(err)
	}
	if cur.CardIndex != 1 || !cur.EasyMarked {
		t.Fatal("easy should stay on same card with EasyMarked=true")
	}
	if s.LastEvent.Kind != EventEasy || s.LastEvent.Easy != card1.Easy || s.LastEvent.Hard != "" {
		t.Fatalf("easy event must not leak Hard word: %+v", s.LastEvent)
	}
	if err := s.NextCard(bard, cur.Number, 1, rng); err != nil {
		t.Fatal(err)
	}
	if s.LastEvent.Kind != EventBank || s.LastEvent.Points != 1 || s.LastEvent.Hard != card1.Hard {
		t.Fatalf("unexpected bank event: %+v", s.LastEvent)
	}

	// Next without Easy = skip (-oopsCost = -1)
	if err := s.NextCard(bard, cur.Number, 2, rng); err != nil {
		t.Fatal(err)
	}
	if s.LastEvent.Kind != EventSkip || s.LastEvent.Points != -1 {
		t.Fatalf("unexpected skip event: %+v", s.LastEvent)
	}

	// Bonk after Easy marked = still loses card and costs oopsCost (-1)
	if err := s.MarkEasy(bard, cur.Number, 3); err != nil {
		t.Fatal(err)
	}
	if err := s.Bonk(opp, cur.Number, 3, rng); err != nil {
		t.Fatal(err)
	}
	if s.LastEvent.Kind != EventBonk || s.LastEvent.Points != -1 || s.LastEvent.By != opp.Nick {
		t.Fatalf("unexpected bonk event: %+v", s.LastEvent)
	}

	// Total so far: +3 + 1 - 1 - 1 = 2
	if got := s.TurnPoints(cur); got != 2 {
		t.Fatalf("TurnPoints = %d, want 2", got)
	}
	if got := s.TeamScore(cur.Team); got != 2 {
		t.Fatalf("TeamScore = %d, want 2", got)
	}
}

func TestScoringWithZeroOopsCost(t *testing.T) {
	rng := testRNG(7)
	s, _, _, _, _ := fourPlayerState(t)
	s.Settings.OopsCost = 0
	bard, _, opp := startIntoTurn(t, s, rng, 1000)
	cur := s.CurrentTurn()

	if err := s.NextCard(bard, cur.Number, 0, rng); err != nil {
		t.Fatal(err)
	}
	if err := s.Bonk(opp, cur.Number, 1, rng); err != nil {
		t.Fatal(err)
	}
	if got := s.TurnPoints(cur); got != 0 {
		t.Fatalf("TurnPoints with oopsCost=0 = %d, want 0", got)
	}
}

func TestBuzzerWithAndWithoutEasyMarked(t *testing.T) {
	t.Run("with Easy marked scores 1", func(t *testing.T) {
		rng := testRNG(10)
		s, _, _, _, _ := fourPlayerState(t)
		bard, _, _ := startIntoTurn(t, s, rng, 1000)
		cur := s.CurrentTurn()
		if err := s.MarkEasy(bard, cur.Number, 0); err != nil {
			t.Fatal(err)
		}
		if s.Expire(s.Deadline - 1) {
			t.Fatal("should not expire before deadline")
		}
		if !s.Expire(s.Deadline) {
			t.Fatal("should expire at deadline")
		}
		if s.Phase != PhaseRecap {
			t.Fatalf("phase = %s, want recap", s.Phase)
		}
		if len(cur.Results) != 1 || cur.Results[0].Outcome != OutcomeEasy || s.TurnPoints(cur) != 1 {
			t.Fatalf("expected 1 pt easy outcome at buzzer, got %+v", cur.Results)
		}
	})

	t.Run("without Easy marked scores 0", func(t *testing.T) {
		rng := testRNG(11)
		s, _, _, _, _ := fourPlayerState(t)
		startIntoTurn(t, s, rng, 1000)
		cur := s.CurrentTurn()
		if !s.Expire(s.Deadline) {
			t.Fatal("should expire at deadline")
		}
		if len(cur.Results) != 1 || cur.Results[0].Outcome != OutcomeZero || s.TurnPoints(cur) != 0 {
			t.Fatalf("expected 0 pt zero outcome at buzzer, got %+v", cur.Results)
		}
	})
}

func TestStaleAndDoublePosts(t *testing.T) {
	rng := testRNG(20)
	s, _, _, _, _ := fourPlayerState(t)
	bard, _, opp := startIntoTurn(t, s, rng, 1000)
	cur := s.CurrentTurn()

	// Bard scores Hard on card 0; simultaneous Bonk on card 0 is stale and harmless.
	if err := s.ScoreHard(bard, cur.Number, 0, rng); err != nil {
		t.Fatal(err)
	}
	if err := s.Bonk(opp, cur.Number, 0, rng); !errors.Is(err, ErrStale) {
		t.Fatalf("expected ErrStale on simultaneous bonk, got %v", err)
	}
	if len(cur.Results) != 1 || cur.Results[0].Outcome != OutcomeHard {
		t.Fatalf("card 0 should resolve once, got %+v", cur.Results)
	}

	// Double Easy on card 1 is stale.
	if err := s.MarkEasy(bard, cur.Number, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkEasy(bard, cur.Number, 1); !errors.Is(err, ErrStale) {
		t.Fatalf("expected ErrStale on double easy, got %v", err)
	}

	// Double NextTurn in recap is stale.
	s.Expire(s.Deadline)
	if err := s.NextTurn(1); err != nil {
		t.Fatal(err)
	}
	if err := s.NextTurn(1); !errors.Is(err, ErrStale) {
		t.Fatalf("expected ErrStale on double next-turn, got %v", err)
	}
}

func TestBonkPermissionAndBardOnlyActions(t *testing.T) {
	rng := testRNG(30)
	s, _, _, _, _ := fourPlayerState(t)
	bard, mate, opp := startIntoTurn(t, s, rng, 1000)
	cur := s.CurrentTurn()

	// Own team (Bard and teammate) cannot bonk.
	if err := s.Bonk(bard, cur.Number, 0, rng); !errors.Is(err, ErrOwnTeam) {
		t.Fatalf("bard bonk = %v, want ErrOwnTeam", err)
	}
	if err := s.Bonk(mate, cur.Number, 0, rng); !errors.Is(err, ErrOwnTeam) {
		t.Fatalf("teammate bonk = %v, want ErrOwnTeam", err)
	}

	// Only Bard can MarkEasy, ScoreHard, NextCard.
	for _, p := range []*Player{mate, opp} {
		if err := s.MarkEasy(p, cur.Number, 0); !errors.Is(err, ErrNotBard) {
			t.Fatalf("%s MarkEasy = %v, want ErrNotBard", p.Nick, err)
		}
		if err := s.ScoreHard(p, cur.Number, 0, rng); !errors.Is(err, ErrNotBard) {
			t.Fatalf("%s ScoreHard = %v, want ErrNotBard", p.Nick, err)
		}
		if err := s.NextCard(p, cur.Number, 0, rng); !errors.Is(err, ErrNotBard) {
			t.Fatalf("%s NextCard = %v, want ErrNotBard", p.Nick, err)
		}
	}
}

func TestBardRotationWithLateJoinLeaveAndClaim(t *testing.T) {
	rng := testRNG(50)
	s, p1, p2, p3, p4 := fourPlayerState(t)
	s.Settings.TurnsPerTeam = 4

	// Start game: find which team goes first.
	if err := s.StartGame(rng); err != nil {
		t.Fatal(err)
	}
	teamA := s.CurrentTurn().Team
	var a1, a2 *Player
	if teamA == TeamRock {
		a1, a2 = p1, p3
	} else {
		a1, a2 = p2, p4
	}
	if s.CurrentTurn().BardNum != a1.Num {
		t.Fatalf("first bard = %d, want %d", s.CurrentTurn().BardNum, a1.Num)
	}

	// Only active team can claim bard; opponent cannot.
	opp := s.teamPlayers(teamA.Other())[0]
	if err := s.ClaimBard(opp); !errors.Is(err, ErrWrongTeam) {
		t.Fatalf("opponent ClaimBard = %v, want ErrWrongTeam", err)
	}
	// Non-bard cannot start turn.
	if err := s.StartTurn(a2, 1, rng, 1000); !errors.Is(err, ErrNotBard) {
		t.Fatalf("non-bard StartTurn = %v, want ErrNotBard", err)
	}

	// Play turn 1 with a1.
	if err := s.StartTurn(a1, 1, rng, 1000); err != nil {
		t.Fatal(err)
	}
	s.Expire(s.Deadline)
	s.NextTurn(1) // turn 2 (teamB)
	t2Bard := s.byNum(s.CurrentTurn().BardNum)
	s.StartTurn(t2Bard, 2, rng, 2000)
	s.Expire(s.Deadline)
	s.NextTurn(2) // turn 3 (teamA -> should rotate to a2)

	if s.CurrentTurn().BardNum != a2.Num {
		t.Fatalf("turn 3 bard = %d, want %d", s.CurrentTurn().BardNum, a2.Num)
	}

	// Late joiner lands on teamA if we remove a2 first or add two players.
	s.Join("id5", "Eve")
	s.Join("id6", "Fay")
	// Whoever landed on teamA has a higher Num than a2.
	teamAMembers := s.teamPlayers(teamA)
	lateOnA := teamAMembers[len(teamAMembers)-1]

	// Finish turn 3 with a2.
	s.StartTurn(a2, 3, rng, 3000)
	s.Expire(s.Deadline)
	s.NextTurn(3) // turn 4 (teamB)
	t4Bard := s.byNum(s.CurrentTurn().BardNum)
	s.StartTurn(t4Bard, 4, rng, 4000)
	s.Expire(s.Deadline)
	s.NextTurn(4) // turn 5 (teamA -> should pick lateOnA before wrapping to a1)

	if s.CurrentTurn().BardNum != lateOnA.Num {
		t.Fatalf("turn 5 bard = %d, want late joiner %d", s.CurrentTurn().BardNum, lateOnA.Num)
	}

	// Teammate claims bard and leaves mid-turn -> turn ends to recap.
	if err := s.ClaimBard(a1); err != nil {
		t.Fatal(err)
	}
	if err := s.StartTurn(a1, 5, rng, 5000); err != nil {
		t.Fatal(err)
	}
	s.Leave(a1.ID)
	if s.Phase != PhaseRecap {
		t.Fatalf("bard leaving mid-turn should move to recap, got %s", s.Phase)
	}
}

func TestRecapCorrectionsDeriveScores(t *testing.T) {
	rng := testRNG(60)
	s, _, _, _, _ := fourPlayerState(t)
	bard, _, opp := startIntoTurn(t, s, rng, 1000)
	cur := s.CurrentTurn()

	s.ScoreHard(bard, cur.Number, 0, rng) // +3
	s.Bonk(opp, cur.Number, 1, rng)       // -1
	s.Expire(s.Deadline)                  // 0 (card 2)

	if got := s.TeamScore(cur.Team); got != 2 {
		t.Fatalf("initial score = %d, want 2", got)
	}

	// Correct card 0 from +3 to +1, card 1 from bonk to 0, card 2 from 0 to +3.
	if err := s.CorrectOutcome(cur.Number, 0, "1"); err != nil {
		t.Fatal(err)
	}
	if err := s.CorrectOutcome(cur.Number, 1, "0"); err != nil {
		t.Fatal(err)
	}
	if err := s.CorrectOutcome(cur.Number, 2, "3"); err != nil {
		t.Fatal(err)
	}
	if got := s.TeamScore(cur.Team); got != 4 {
		t.Fatalf("corrected score = %d, want 4", got)
	}

	// Correct card 2 to oops (-1) -> total 1 + 0 - 1 = 0.
	if err := s.CorrectOutcome(cur.Number, 2, "oops"); err != nil {
		t.Fatal(err)
	}
	if got := s.TeamScore(cur.Team); got != 0 {
		t.Fatalf("oops-corrected score = %d, want 0", got)
	}
}

func TestDeckNoRepeatAcrossGames(t *testing.T) {
	// A 12-card deck lets the test run through the whole deck.
	full := deck
	deck = full[:12]
	t.Cleanup(func() { deck = full })

	rng := testRNG(70)
	s, _, _, _, _ := fourPlayerState(t)
	s.Settings.TurnsPerTeam = 2

	seen := map[Card]bool{}
	drawAndRecord := func(bard *Player, turnNum, cardIdx int) {
		c := s.CurrentTurn().ActiveCard
		if seen[c] {
			t.Fatalf("card %+v repeated before deck exhausted (seen %d/%d)", c, len(seen), len(deck))
		}
		seen[c] = true
		if err := s.ScoreHard(bard, turnNum, cardIdx, rng); err != nil {
			t.Fatal(err)
		}
	}

	// Play through a full 4-turn game, drawing 2 cards per turn = 8 cards (< len(deck)=12).
	s.StartGame(rng)
	for turn := 1; turn <= 4; turn++ {
		cur := s.CurrentTurn()
		bard := s.byNum(cur.BardNum)
		s.StartTurn(bard, turn, rng, int64(turn)*10000)
		drawAndRecord(bard, turn, 0)
		drawAndRecord(bard, turn, 1)
		// Active card at buzzer is also drawn from deck:
		c := cur.ActiveCard
		if seen[c] {
			t.Fatalf("card %+v repeated before deck exhausted", c)
		}
		seen[c] = true
		s.Expire(s.Deadline)
		s.NextTurn(turn)
	}
	if s.Phase != PhaseOver {
		t.Fatalf("phase = %s, want over", s.Phase)
	}
	// That used 4 * 3 = 12 cards (full deck). PlayAgain should keep deck state and reshuffle cleanly.
	if len(seen) != len(deck) {
		t.Fatalf("expected all %d cards seen, got %d", len(deck), len(seen))
	}
	if err := s.PlayAgain(rng); err != nil {
		t.Fatal(err)
	}
	if s.Phase != PhaseReady {
		t.Fatalf("PlayAgain phase = %s, want ready", s.Phase)
	}
	// Verify partial deck continuation across PlayAgain too:
	s2, _, _, _, _ := fourPlayerState(t)
	s2.Settings.TurnsPerTeam = 2
	seen2 := map[Card]bool{}
	s2.StartGame(rng)
	for turn := 1; turn <= 4; turn++ {
		cur := s2.CurrentTurn()
		bard := s2.byNum(cur.BardNum)
		s2.StartTurn(bard, turn, rng, int64(turn)*10000)
		seen2[cur.ActiveCard] = true
		s2.Expire(s2.Deadline)
		s2.NextTurn(turn)
	}
	// 4 cards used in game 1; remaining 8 in game 2 must not repeat any of the first 4.
	s2.PlayAgain(rng)
	cur := s2.CurrentTurn()
	bard := s2.byNum(cur.BardNum)
	s2.StartTurn(bard, 1, rng, 99999)
	for i := range len(deck) - 4 {
		c := cur.ActiveCard
		if seen2[c] {
			t.Fatalf("card %+v repeated across PlayAgain before deck exhausted", c)
		}
		seen2[c] = true
		if i < len(deck)-5 {
			s2.ScoreHard(bard, 1, i, rng)
		}
	}
}

func TestGameOverAndAwards(t *testing.T) {
	rng := testRNG(80)
	s, _, _, _, _ := fourPlayerState(t)
	s.Settings.TurnsPerTeam = 2

	s.StartGame(rng)
	var firstTeam Team
	var bonker *Player
	for turn := 1; turn <= 4; turn++ {
		cur := s.CurrentTurn()
		if turn == 1 {
			firstTeam = cur.Team
		}
		bard := s.byNum(cur.BardNum)
		opp := s.teamPlayers(cur.Team.Other())[0]
		s.StartTurn(bard, turn, rng, int64(turn)*10000)
		if turn == 1 {
			// Turn 1 scores 6 points (two Hards).
			s.ScoreHard(bard, turn, 0, rng)
			s.ScoreHard(bard, turn, 1, rng)
		} else if turn == 2 {
			// Turn 2 gets bonked twice by opp.
			bonker = opp
			s.Bonk(opp, turn, 0, rng)
			s.Bonk(opp, turn, 1, rng)
		}
		s.Expire(s.Deadline)
		s.NextTurn(turn)
	}

	if s.Phase != PhaseOver {
		t.Fatalf("phase = %s, want over", s.Phase)
	}
	rm := &Room{Code: "TEST", Version: 1, State: s}
	v := buildView(rm, s.Players[0].ID, "v1", 50000)
	wantWinner := firstTeam.Label() + " wins!"
	if v.WinnerLabel != wantWinner {
		t.Fatalf("WinnerLabel = %q, want %q", v.WinnerLabel, wantWinner)
	}
	if len(v.BestTurns) != 1 || v.BestTurns[0].Points != 6 {
		t.Fatalf("BestTurns = %+v, want 1 turn with 6 pts", v.BestTurns)
	}
	if len(v.BestBards) != 1 || v.BestBards[0].Value != 6 {
		t.Fatalf("BestBards = %+v, want 1 bard with 6 pts", v.BestBards)
	}
	if len(v.MostBonks) != 1 || v.MostBonks[0].Nick != bonker.Nick || v.MostBonks[0].Value != 2 {
		t.Fatalf("MostBonks = %+v, want %s with 2", v.MostBonks, bonker.Nick)
	}
}

func TestMidTurnJoinSitsOut(t *testing.T) {
	rng := testRNG(91)
	s, _, _, _, _ := fourPlayerState(t)
	bard, mate, opp := startIntoTurn(t, s, rng, 1000)
	cur := s.CurrentTurn()
	rm := &Room{Code: "TEST", Version: 1, State: s}

	// Same-cookie Join by someone still in the room only renames and must not sit them out.
	if err := s.Join(opp.ID, "Renamed"); err != nil {
		t.Fatal(err)
	}
	if opp.Nick != "Renamed" || opp.JoinedTurn != 0 {
		t.Fatalf("rename should not sit out: %+v", opp)
	}
	vOpp := buildView(rm, opp.ID, "v1", 2000)
	if vOpp.SittingOut || !vOpp.ShowFullCard || !vOpp.IsOpponent {
		t.Fatalf("renamed opponent should still play normally: %+v", vOpp)
	}

	// Empty the opposing team so mate rejoining lands on the opposing team.
	for _, p := range s.teamPlayers(cur.Team.Other()) {
		s.Leave(p.ID)
	}
	mateID := mate.ID
	s.Leave(mateID)
	if err := s.Join(mateID, "Rejoiner"); err != nil {
		t.Fatal(err)
	}
	rejoined := s.player(mateID)
	if rejoined.Team == cur.Team {
		t.Fatalf("expected rejoiner on opposing team, got %s", rejoined.Team)
	}
	if rejoined.JoinedTurn != cur.Number {
		t.Fatalf("JoinedTurn = %d, want %d", rejoined.JoinedTurn, cur.Number)
	}

	// Sitting-out player gets no card and cannot bonk.
	v := buildView(rm, mateID, "v1", 2000)
	if !v.SittingOut || v.IsOpponent || v.ShowFullCard || v.CardEasy != "" || v.CardHard != "" {
		t.Fatalf("sitting-out player view leaked card or bonk UI: %+v", v)
	}
	if err := s.Bonk(rejoined, cur.Number, 0, rng); !errors.Is(err, ErrSittingOut) {
		t.Fatalf("sitting-out Bonk = %v, want ErrSittingOut", err)
	}

	// Once Easy is marked, sitting-out player sees Easy only (like a teammate), never Hard.
	if err := s.MarkEasy(bard, cur.Number, 0); err != nil {
		t.Fatal(err)
	}
	v = buildView(rm, mateID, "v1", 2000)
	if !v.SittingOut || v.ShowFullCard || !v.ShowEasyOnly || v.CardEasy != cur.ActiveCard.Easy || v.CardHard != "" {
		t.Fatalf("sitting-out view after Easy = %+v", v)
	}
	if err := s.Bonk(rejoined, cur.Number, 0, rng); !errors.Is(err, ErrSittingOut) {
		t.Fatalf("sitting-out Bonk after Easy = %v, want ErrSittingOut", err)
	}

	// From recap on, they play normally.
	s.Expire(s.Deadline)
	if rejoined.JoinedTurn != 0 {
		t.Fatalf("JoinedTurn should clear on turn end, got %d", rejoined.JoinedTurn)
	}
	if err := s.NextTurn(cur.Number); err != nil {
		t.Fatal(err)
	}
	nextCur := s.CurrentTurn()
	if nextCur.BardNum != rejoined.Num {
		t.Fatalf("rejoined player should be eligible as Bard on next turn, got %d want %d", nextCur.BardNum, rejoined.Num)
	}

	// Old JSON row without joined_turn unmarshals cleanly with JoinedTurn=0.
	var decoded Player
	if err := json.Unmarshal([]byte(`{"id":"old","num":9,"nick":"Old","team":"rock"}`), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.JoinedTurn != 0 {
		t.Fatalf("old row JoinedTurn = %d, want 0", decoded.JoinedTurn)
	}
}

func TestMidGameTeamSwitchAndBardRecovery(t *testing.T) {
	rng := testRNG(92)
	s, _, _, _, _ := fourPlayerState(t)
	if err := s.StartGame(rng); err != nil {
		t.Fatal(err)
	}
	cur := s.CurrentTurn()
	bard := s.byNum(cur.BardNum)
	var mate, opp1, opp2 *Player
	for _, p := range s.Players {
		if p.Team == cur.Team && p != bard {
			mate = p
		} else if p.Team != cur.Team {
			if opp1 == nil {
				opp1 = p
			} else {
				opp2 = p
			}
		}
	}

	// Both teams have 2 players: cannot switch in ready.
	if s.CanSwitchTeam() {
		t.Fatal("should not allow team switch when both teams have >= minPerTeam")
	}
	if err := s.SetTeam(bard, cur.Team.Other()); !errors.Is(err, ErrPhase) {
		t.Fatalf("SetTeam with full teams = %v, want ErrPhase", err)
	}

	// Drop opposing team below minPerTeam -> switching allowed in ready.
	s.Leave(opp2.ID)
	if !s.CanSwitchTeam() {
		t.Fatal("should allow team switch in ready when a team is short")
	}
	// Waiting Bard switches team -> next Bard chosen on active team.
	if err := s.SetTeam(bard, cur.Team.Other()); err != nil {
		t.Fatalf("waiting bard SetTeam: %v", err)
	}
	if cur.BardNum != mate.Num || cur.BardNick != mate.Nick {
		t.Fatalf("bard after switch = (%d, %q), want (%d, %q)", cur.BardNum, cur.BardNick, mate.Num, mate.Nick)
	}

	// Last player on active team switches away -> BardNum becomes 0.
	if err := s.SetTeam(mate, cur.Team.Other()); err != nil {
		t.Fatalf("last active player SetTeam: %v", err)
	}
	if cur.BardNum != 0 || cur.BardNick != "" {
		t.Fatalf("bard when active team empty = (%d, %q), want (0, \"\")", cur.BardNum, cur.BardNick)
	}

	// Someone switches onto empty active team -> becomes Bard.
	if err := s.SetTeam(opp1, cur.Team); err != nil {
		t.Fatalf("SetTeam onto empty active team: %v", err)
	}
	if cur.BardNum != opp1.Num || cur.BardNick != opp1.Nick {
		t.Fatalf("bard after SetTeam arrival = (%d, %q), want (%d, %q)", cur.BardNum, cur.BardNick, opp1.Num, opp1.Nick)
	}

	// Empty active team again and have someone arrive by Join -> becomes Bard.
	s.Leave(opp1.ID)
	if cur.BardNum != 0 {
		t.Fatalf("expected BardNum=0 after last active player left, got %d", cur.BardNum)
	}
	if err := s.Join("id5", "Eve"); err != nil {
		t.Fatal(err)
	}
	eve := s.player("id5")
	if eve.Team != cur.Team || cur.BardNum != eve.Num || cur.BardNick != eve.Nick {
		t.Fatalf("joiner onto empty active team should become bard: eve=%+v cur=%+v", eve, cur)
	}

	// Start turn while active team is still short (1 vs 2): NEVER allow SetTeam in PhaseTurn.
	if err := s.StartTurn(eve, cur.Number, rng, 1000); err != nil {
		t.Fatal(err)
	}
	if s.CanSwitchTeam() {
		t.Fatal("must never allow team switch in PhaseTurn")
	}
	if err := s.SetTeam(bard, cur.Team); !errors.Is(err, ErrPhase) {
		t.Fatalf("SetTeam during PhaseTurn = %v, want ErrPhase", err)
	}

	// Expire to recap: active team is still short (1 vs 2), so switching is allowed again.
	s.Expire(s.Deadline)
	if !s.CanSwitchTeam() {
		t.Fatal("should allow team switch in PhaseRecap when a team is short")
	}
	if err := s.SetTeam(bard, cur.Team); err != nil {
		t.Fatalf("SetTeam in recap: %v", err)
	}
	// Now teams are 2 vs 1 -> wait: eve+bard = 2 on active, mate = 1 on other -> still short.
	// Add a 4th player so both teams have 2 -> switching disallowed in recap.
	if err := s.Join("id6", "Fay"); err != nil {
		t.Fatal(err)
	}
	if s.CanSwitchTeam() {
		t.Fatal("should disallow team switch in recap once both teams have >= minPerTeam")
	}
	if err := s.SetTeam(bard, cur.Team.Other()); !errors.Is(err, ErrPhase) {
		t.Fatalf("SetTeam in balanced recap = %v, want ErrPhase", err)
	}
}
