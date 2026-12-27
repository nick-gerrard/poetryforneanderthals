package main

import "math/rand/v2"

// Turn actions, buzzer expiry, recap corrections, and derived scoring.
// All functions are pure mutations/queries on State.

func (s *State) checkTurnCard(turnNum, cardIdx int) (*Turn, error) {
	cur := s.CurrentTurn()
	if s.Phase != PhaseTurn || cur == nil || cur.Number != turnNum || cur.CardIndex != cardIdx {
		return nil, ErrStale
	}
	return cur, nil
}

func (s *State) recordEvent(kind EventKind, points int, by, easy, hard string) {
	s.EventSeq++
	s.LastEvent = LastEvent{
		Seq:    s.EventSeq,
		Kind:   kind,
		Points: points,
		By:     by,
		Easy:   easy,
		Hard:   hard,
	}
}

func (s *State) MarkEasy(me *Player, turnNum, cardIdx int) error {
	cur, err := s.checkTurnCard(turnNum, cardIdx)
	if err != nil {
		return err
	}
	if me.Num != cur.BardNum {
		return ErrNotBard
	}
	if cur.EasyMarked {
		return ErrStale
	}
	cur.EasyMarked = true
	// Card is still active, so Hard is intentionally omitted from LastEvent.
	s.recordEvent(EventEasy, 1, "", cur.ActiveCard.Easy, "")
	return nil
}

func (s *State) ScoreHard(me *Player, turnNum, cardIdx int, rng *rand.Rand) error {
	cur, err := s.checkTurnCard(turnNum, cardIdx)
	if err != nil {
		return err
	}
	if me.Num != cur.BardNum {
		return ErrNotBard
	}
	card := cur.ActiveCard
	cur.Results = append(cur.Results, CardResult{Card: card, Outcome: OutcomeHard})
	s.recordEvent(EventHard, 3, "", card.Easy, card.Hard)
	cur.CardIndex++
	cur.EasyMarked = false
	cur.ActiveCard = s.drawCard(rng)
	return nil
}

func (s *State) NextCard(me *Player, turnNum, cardIdx int, rng *rand.Rand) error {
	cur, err := s.checkTurnCard(turnNum, cardIdx)
	if err != nil {
		return err
	}
	if me.Num != cur.BardNum {
		return ErrNotBard
	}
	card := cur.ActiveCard
	if cur.EasyMarked {
		cur.Results = append(cur.Results, CardResult{Card: card, Outcome: OutcomeEasy})
		s.recordEvent(EventBank, 1, "", card.Easy, card.Hard)
	} else {
		cur.Results = append(cur.Results, CardResult{Card: card, Outcome: OutcomeSkip})
		s.recordEvent(EventSkip, -s.Settings.OopsCost, "", card.Easy, card.Hard)
	}
	cur.CardIndex++
	cur.EasyMarked = false
	cur.ActiveCard = s.drawCard(rng)
	return nil
}

func (s *State) Bonk(me *Player, turnNum, cardIdx int, rng *rand.Rand) error {
	cur, err := s.checkTurnCard(turnNum, cardIdx)
	if err != nil {
		return err
	}
	if me.Team == cur.Team {
		return ErrOwnTeam
	}
	if s.isSittingOut(me) {
		return ErrSittingOut
	}
	card := cur.ActiveCard
	cur.Results = append(cur.Results, CardResult{
		Card:         card,
		Outcome:      OutcomeBonk,
		BonkedByNum:  me.Num,
		BonkedByNick: me.Nick,
	})
	s.recordEvent(EventBonk, -s.Settings.OopsCost, me.Nick, card.Easy, card.Hard)
	cur.CardIndex++
	cur.EasyMarked = false
	cur.ActiveCard = s.drawCard(rng)
	return nil
}

func (s *State) finishTurn() {
	if cur := s.CurrentTurn(); cur != nil {
		out := OutcomeZero
		if cur.EasyMarked {
			out = OutcomeEasy
		}
		cur.Results = append(cur.Results, CardResult{Card: cur.ActiveCard, Outcome: out})
		cur.ActiveCard = Card{}
		cur.EasyMarked = false
	}
	s.Deadline = 0
	s.Phase = PhaseRecap
	s.clearSitOut()
}

func (s *State) Expire(nowMs int64) bool {
	if s.Phase != PhaseTurn || !expired(s.Deadline, nowMs) {
		return false
	}
	s.finishTurn()
	return true
}

func expired(deadline, nowMs int64) bool { return deadline > 0 && nowMs >= deadline }

// ---------- recap & end ----------

func (s *State) CorrectOutcome(turnNum, cardIdx int, choice string) error {
	cur := s.CurrentTurn()
	if s.Phase != PhaseRecap || cur == nil || cur.Number != turnNum {
		return ErrStale
	}
	if cardIdx < 0 || cardIdx >= len(cur.Results) {
		return ErrBadChoice
	}
	res := &cur.Results[cardIdx]
	switch choice {
	case "3":
		res.Outcome = OutcomeHard
	case "1":
		res.Outcome = OutcomeEasy
	case "0":
		res.Outcome = OutcomeZero
	case "oops":
		if res.Outcome != OutcomeBonk {
			res.Outcome = OutcomeSkip
		}
	default:
		return ErrBadChoice
	}
	return nil
}

func (s *State) NextTurn(turnNum int) error {
	cur := s.CurrentTurn()
	if s.Phase != PhaseRecap || cur == nil || cur.Number != turnNum {
		return ErrStale
	}
	if len(s.Turns) >= s.Settings.TurnsPerTeam*2 {
		s.Phase = PhaseOver
		return nil
	}
	s.beginReady(cur.Team.Other())
	return nil
}

func (s *State) PlayAgain(rng *rand.Rand) error {
	if s.Phase != PhaseOver {
		return ErrStale
	}
	s.Turns = nil
	s.Deadline = 0
	s.LastEvent = LastEvent{}
	s.LastBardNum = map[Team]int{}
	s.clearSitOut()
	if !s.CanStart() {
		s.Phase = PhaseLobby
		return nil
	}
	startTeam := TeamRock
	if rng.IntN(2) == 1 {
		startTeam = TeamTusk
	}
	s.beginReady(startTeam)
	return nil
}

func (s *State) EndGame() {
	s.Phase = PhaseLobby
	s.Turns = nil
	s.Deadline = 0
	s.LastEvent = LastEvent{}
	s.LastBardNum = map[Team]int{}
	s.clearSitOut()
}

// ---------- scoring (derived from recorded outcomes) ----------

func (s *State) OutcomePoints(o Outcome) int {
	switch o {
	case OutcomeHard:
		return 3
	case OutcomeEasy:
		return 1
	case OutcomeSkip, OutcomeBonk:
		return -s.Settings.OopsCost
	default:
		return 0
	}
}

func (s *State) TurnPoints(t *Turn) int {
	total := 0
	for _, r := range t.Results {
		total += s.OutcomePoints(r.Outcome)
	}
	return total
}

func (s *State) TeamScore(team Team) int {
	total := 0
	for i := range s.Turns {
		if s.Turns[i].Team == team {
			total += s.TurnPoints(&s.Turns[i])
		}
	}
	return total
}
