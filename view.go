package main

import (
	"fmt"
	"slices"
)

// RoomView is everything one player's page shows. Secrecy is enforced here:
// the Bard's teammates never receive the current card's words (except Easy
// once marked), and Player.ID (the secret cookie) is never included.
type RoomView struct {
	AssetV       string
	Code         string
	Version      int64
	Public       bool
	Phase        Phase
	PollMs       int
	Me           PersonView
	RockPlayers  []PersonView
	TuskPlayers  []PersonView
	RockScore    int
	TuskScore    int
	TurnsPerTeam int
	TotalTurns   int
	OopsCost     int
	LastEvent    LastEvent

	// lobby
	Options  []OptionView
	CanStart bool

	// ready / turn / recap
	TurnNum         int
	ActiveTeam      Team
	ActiveTeamLabel string
	BardNum         int
	BardNick        string
	IsBard          bool
	IsActiveTeam    bool
	IsOpponent      bool
	CanClaimBard    bool
	CanSwitchTeam   bool

	// turn
	CardIndex    int
	RemainingMs  int64
	TotalMs      int64
	SittingOut   bool
	ShowFullCard bool
	ShowEasyOnly bool
	CardEasy     string
	CardHard     string
	EasyMarked   bool
	TurnPoints   int
	Resolved     []CardResultView

	// recap
	Results    []CardResultView
	IsLastTurn bool

	// over
	WinnerLabel  string
	BestTurns    []BestTurnView
	BestBards    []AwardView
	MostBonks    []AwardView
	CanPlayAgain bool
}

type PersonView struct {
	Num  int
	Nick string
	Team Team
	You  bool
}

type OptionView struct {
	Label, Name string
	Choices     []ChoiceView
}

type ChoiceView struct {
	Value int
	Label string
	On    bool
}

type CardResultView struct {
	Idx          int
	Easy         string
	Hard         string
	Outcome      Outcome
	OutcomeGroup string // "3", "1", "0", or "oops"
	Points       int
	PointsLabel  string
	BonkedBy     string
}

type BestTurnView struct {
	TurnNum   int
	TeamLabel string
	BardNick  string
	Points    int
}

type AwardView struct {
	Nick  string
	Value int
}

func timerLabel(sec int) string {
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

func oopsLabel(cost int) string {
	if cost == 0 {
		return "0"
	}
	return fmt.Sprintf("-%d", cost)
}

func option(label, name string, choices []int, cur int, show func(int) string) OptionView {
	o := OptionView{Label: label, Name: name}
	for _, c := range choices {
		o.Choices = append(o.Choices, ChoiceView{c, show(c), c == cur})
	}
	return o
}

func formatPoints(pts int) string {
	if pts > 0 {
		return fmt.Sprintf("+%d", pts)
	}
	return fmt.Sprintf("%d", pts)
}

func outcomeGroup(o Outcome) string {
	switch o {
	case OutcomeHard:
		return "3"
	case OutcomeEasy:
		return "1"
	case OutcomeSkip, OutcomeBonk:
		return "oops"
	default:
		return "0"
	}
}

// buildView returns nil when pid isn't in the room.
func buildView(rm *Room, pid, assetV string, nowMs int64) *RoomView {
	s := rm.State
	me := s.player(pid)
	if me == nil {
		return nil
	}
	pollMs := 2500
	if s.Phase == PhaseTurn {
		pollMs = 1000
	}
	v := &RoomView{
		AssetV:        assetV,
		Code:          rm.Code,
		Version:       rm.Version,
		Public:        rm.Public,
		Phase:         s.Phase,
		PollMs:        pollMs,
		RockScore:     s.TeamScore(TeamRock),
		TuskScore:     s.TeamScore(TeamTusk),
		TurnsPerTeam:  s.Settings.TurnsPerTeam,
		TotalTurns:    s.Settings.TurnsPerTeam * 2,
		OopsCost:      s.Settings.OopsCost,
		LastEvent:     s.LastEvent,
		CanSwitchTeam: s.CanSwitchTeam(),
	}
	for _, p := range s.Players {
		pv := PersonView{Num: p.Num, Nick: p.Nick, Team: p.Team, You: p == me}
		if p == me {
			v.Me = pv
		}
		if p.Team == TeamRock {
			v.RockPlayers = append(v.RockPlayers, pv)
		} else {
			v.TuskPlayers = append(v.TuskPlayers, pv)
		}
	}

	cur := s.CurrentTurn()
	if cur != nil && (s.Phase == PhaseReady || s.Phase == PhaseTurn || s.Phase == PhaseRecap) {
		v.TurnNum = cur.Number
		v.ActiveTeam = cur.Team
		v.ActiveTeamLabel = cur.Team.Label()
		v.BardNum = cur.BardNum
		v.BardNick = cur.BardNick
		v.IsBard = me.Num == cur.BardNum
		v.IsActiveTeam = me.Team == cur.Team
		v.IsOpponent = me.Team != cur.Team
		v.TurnPoints = s.TurnPoints(cur)
	}

	switch s.Phase {
	case PhaseLobby:
		plain := func(n int) string { return fmt.Sprint(n) }
		v.Options = []OptionView{
			option("Turn length", "turn_sec", turnSecChoices, s.Settings.TurnSec, timerLabel),
			option("Turns per team", "turns_per_team", turnsPerTeamChoices, s.Settings.TurnsPerTeam, plain),
			option("Oops cost", "oops_cost", oopsCostChoices, s.Settings.OopsCost, oopsLabel),
		}
		v.CanStart = s.CanStart()

	case PhaseReady:
		if cur != nil {
			v.CanClaimBard = me.Team == cur.Team && me.Num != cur.BardNum
		}

	case PhaseTurn:
		if cur != nil {
			v.CardIndex = cur.CardIndex
			v.EasyMarked = cur.EasyMarked
			v.TotalMs = int64(s.Settings.TurnSec) * 1000
			v.SittingOut = s.isSittingOut(me)
			if v.SittingOut {
				v.IsOpponent = false
			}
			if s.Deadline > nowMs {
				v.RemainingMs = s.Deadline - nowMs
			}
			// Only the Bard and the opposing team see the full card.
			// The Bard's teammates and anyone sitting out never see Hard,
			// and only see Easy once marked.
			if !v.SittingOut && (v.IsBard || v.IsOpponent) {
				v.ShowFullCard = true
				v.CardEasy = cur.ActiveCard.Easy
				v.CardHard = cur.ActiveCard.Hard
			} else if cur.EasyMarked {
				v.ShowEasyOnly = true
				v.CardEasy = cur.ActiveCard.Easy
			}
			v.Resolved = buildResults(s, cur.Results)
		}

	case PhaseRecap:
		if cur != nil {
			v.Results = buildResults(s, cur.Results)
			v.IsLastTurn = len(s.Turns) >= s.Settings.TurnsPerTeam*2
		}

	case PhaseOver:
		v.CanPlayAgain = s.CanStart()
		switch {
		case v.RockScore > v.TuskScore:
			v.WinnerLabel = "Rock wins!"
		case v.TuskScore > v.RockScore:
			v.WinnerLabel = "Tusk wins!"
		default:
			v.WinnerLabel = "It's a tie!"
		}
		v.BestTurns, v.BestBards, v.MostBonks = buildOverStats(s)
	}
	return v
}

func buildResults(s *State, results []CardResult) []CardResultView {
	out := make([]CardResultView, len(results))
	for i, r := range results {
		pts := s.OutcomePoints(r.Outcome)
		bonkedBy := ""
		if r.Outcome == OutcomeBonk {
			bonkedBy = r.BonkedByNick
		}
		out[i] = CardResultView{
			Idx:          i,
			Easy:         r.Card.Easy,
			Hard:         r.Card.Hard,
			Outcome:      r.Outcome,
			OutcomeGroup: outcomeGroup(r.Outcome),
			Points:       pts,
			PointsLabel:  formatPoints(pts),
			BonkedBy:     bonkedBy,
		}
	}
	return out
}

func buildOverStats(s *State) (bestTurns []BestTurnView, bestBards []AwardView, mostBonks []AwardView) {
	if len(s.Turns) == 0 {
		return nil, nil, nil
	}
	// Best single turn(s).
	maxTurnPts := s.TurnPoints(&s.Turns[0])
	for i := range s.Turns {
		if pts := s.TurnPoints(&s.Turns[i]); pts > maxTurnPts {
			maxTurnPts = pts
		}
	}
	for i := range s.Turns {
		t := &s.Turns[i]
		if pts := s.TurnPoints(t); pts == maxTurnPts {
			bestTurns = append(bestTurns, BestTurnView{
				TurnNum:   t.Number,
				TeamLabel: t.Team.Label(),
				BardNick:  t.BardNick,
				Points:    pts,
			})
		}
	}

	// Best bard(s) by total points scored across their turns.
	var bardOrder []int
	bardPts := map[int]int{}
	bardNames := map[int]string{}
	for i := range s.Turns {
		t := &s.Turns[i]
		if t.BardNum == 0 {
			continue
		}
		if !slices.Contains(bardOrder, t.BardNum) {
			bardOrder = append(bardOrder, t.BardNum)
		}
		bardPts[t.BardNum] += s.TurnPoints(t)
		bardNames[t.BardNum] = t.BardNick
	}
	if len(bardOrder) > 0 {
		maxBard := bardPts[bardOrder[0]]
		for _, num := range bardOrder[1:] {
			if bardPts[num] > maxBard {
				maxBard = bardPts[num]
			}
		}
		for _, num := range bardOrder {
			if bardPts[num] == maxBard {
				bestBards = append(bestBards, AwardView{Nick: bardNames[num], Value: maxBard})
			}
		}
	}

	// Most bonks given (only if at least one bonk occurred).
	var bonkOrder []int
	bonkCounts := map[int]int{}
	bonkNames := map[int]string{}
	for i := range s.Turns {
		for _, r := range s.Turns[i].Results {
			if r.Outcome != OutcomeBonk || r.BonkedByNum == 0 {
				continue
			}
			if !slices.Contains(bonkOrder, r.BonkedByNum) {
				bonkOrder = append(bonkOrder, r.BonkedByNum)
			}
			bonkCounts[r.BonkedByNum]++
			bonkNames[r.BonkedByNum] = r.BonkedByNick
		}
	}
	if len(bonkOrder) > 0 {
		maxBonk := 0
		for _, num := range bonkOrder {
			if bonkCounts[num] > maxBonk {
				maxBonk = bonkCounts[num]
			}
		}
		for _, num := range bonkOrder {
			if bonkCounts[num] == maxBonk {
				mostBonks = append(mostBonks, AwardView{Nick: bonkNames[num], Value: maxBonk})
			}
		}
	}
	return bestTurns, bestBards, mostBonks
}

type LobbyRow struct {
	Code, Status string
	Players      int
}

func buildLobby(rooms []*Room) []LobbyRow {
	var out []LobbyRow
	for _, rm := range rooms {
		if len(rm.State.Players) == 0 {
			continue
		}
		status := "In cave"
		if rm.State.Phase != PhaseLobby {
			status = fmt.Sprintf("Turn %d of %d", len(rm.State.Turns), rm.State.Settings.TurnsPerTeam*2)
		}
		out = append(out, LobbyRow{rm.Code, status, len(rm.State.Players)})
	}
	return out
}
