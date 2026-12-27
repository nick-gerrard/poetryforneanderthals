package main

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"unicode"
)

// Pure game rules: no database, no HTTP. A room's whole State is stored as one
// JSON blob, so everything here can be tested directly.

type Team string

const (
	TeamRock Team = "rock"
	TeamTusk Team = "tusk"
)

func (t Team) Other() Team {
	if t == TeamRock {
		return TeamTusk
	}
	return TeamRock
}

func (t Team) Label() string {
	if t == TeamRock {
		return "Rock"
	}
	return "Tusk"
}

type Phase string

const (
	PhaseLobby Phase = "lobby"
	PhaseReady Phase = "ready"
	PhaseTurn  Phase = "turn"
	PhaseRecap Phase = "recap"
	PhaseOver  Phase = "over"
)

type Outcome string

const (
	OutcomeHard Outcome = "hard" // 3 points
	OutcomeEasy Outcome = "easy" // 1 point
	OutcomeZero Outcome = "zero" // 0 points (buzzer without Easy, or corrected to 0)
	OutcomeSkip Outcome = "skip" // -oopsCost (skipped, or corrected to oops)
	OutcomeBonk Outcome = "bonk" // -oopsCost (bonked by opponent)
)

type EventKind string

const (
	EventEasy EventKind = "easy"
	EventHard EventKind = "hard"
	EventBank EventKind = "bank"
	EventSkip EventKind = "skip"
	EventBonk EventKind = "bonk"
)

const (
	minPerTeam = 2
	maxPlayers = 20
)

var (
	turnSecChoices      = []int{60, 90, 120, 180}
	turnsPerTeamChoices = []int{2, 3, 4, 6}
	oopsCostChoices     = []int{0, 1}
)

var (
	ErrPhase      = errors.New("The game has moved on")
	ErrStale      = errors.New("stale action")
	ErrFewPlayers = errors.New("Each team needs at least 2 players")
	ErrNotBard    = errors.New("Only the Bard can do that")
	ErrOwnTeam    = errors.New("You cannot bonk your own team")
	ErrWrongTeam  = errors.New("Only players on the active team can be the Bard")
	ErrBadChoice  = errors.New("Pick one of the options")
	ErrSittingOut = errors.New("You sit out this turn")
)

type Settings struct {
	TurnSec      int `json:"turn_sec"`
	TurnsPerTeam int `json:"turns_per_team"`
	OopsCost     int `json:"oops_cost"`
}

type Player struct {
	ID         string `json:"id"`  // secret cookie value: never render it
	Num        int    `json:"num"` // public handle and join order
	Nick       string `json:"nick"`
	Team       Team   `json:"team"`
	JoinedTurn int    `json:"joined_turn,omitempty"` // turn number if joined during PhaseTurn
}

type CardResult struct {
	Card         Card    `json:"card"`
	Outcome      Outcome `json:"outcome"`
	BonkedByNum  int     `json:"bonked_by_num,omitempty"`
	BonkedByNick string  `json:"bonked_by_nick,omitempty"`
}

type Turn struct {
	Number     int          `json:"number"`
	Team       Team         `json:"team"`
	BardNum    int          `json:"bard_num"`
	BardNick   string       `json:"bard_nick"`
	ActiveCard Card         `json:"active_card,omitempty"`
	CardIndex  int          `json:"card_index"`
	EasyMarked bool         `json:"easy_marked"`
	Results    []CardResult `json:"results,omitempty"`
}

// LastEvent is exposed as data-* attributes so clients can animate the latest
// card event. Hard is empty for EventEasy so the unresolved Hard word never leaks.
type LastEvent struct {
	Seq    int64     `json:"seq,omitempty"`
	Kind   EventKind `json:"kind,omitempty"`
	Points int       `json:"points,omitempty"`
	By     string    `json:"by,omitempty"`
	Easy   string    `json:"easy,omitempty"`
	Hard   string    `json:"hard,omitempty"`
}

type State struct {
	Phase       Phase        `json:"phase"`
	Settings    Settings     `json:"settings"`
	Players     []*Player    `json:"players"`
	NextNum     int          `json:"next_num"`
	Turns       []Turn       `json:"turns,omitempty"`
	Deadline    int64        `json:"deadline"` // unix ms; 0 = none
	LastBardNum map[Team]int `json:"last_bard_num,omitempty"`
	EventSeq    int64        `json:"event_seq,omitempty"`
	LastEvent   LastEvent    `json:"last_event,omitempty"`
	DeckOrder   []int        `json:"deck_order,omitempty"`
	DeckPos     int          `json:"deck_pos,omitempty"`
}

func NewState() *State {
	return &State{
		Phase: PhaseLobby,
		Settings: Settings{
			TurnSec:      180,
			TurnsPerTeam: 3,
			OopsCost:     1,
		},
	}
}

func (s *State) num() int { s.NextNum++; return s.NextNum }

func (s *State) player(id string) *Player {
	for _, p := range s.Players {
		if id != "" && p.ID == id {
			return p
		}
	}
	return nil
}

func (s *State) byNum(num int) *Player {
	for _, p := range s.Players {
		if p.Num == num {
			return p
		}
	}
	return nil
}

func (s *State) teamPlayers(team Team) (out []*Player) {
	for _, p := range s.Players {
		if p.Team == team {
			out = append(out, p)
		}
	}
	return out
}

func (s *State) CurrentTurn() *Turn {
	if len(s.Turns) == 0 {
		return nil
	}
	return &s.Turns[len(s.Turns)-1]
}

func (s *State) CanStart() bool {
	return len(s.teamPlayers(TeamRock)) >= minPerTeam && len(s.teamPlayers(TeamTusk)) >= minPerTeam
}

func (s *State) CanSwitchTeam() bool {
	switch s.Phase {
	case PhaseLobby:
		return true
	case PhaseReady, PhaseRecap:
		return !s.CanStart()
	default:
		return false
	}
}

func (s *State) isSittingOut(p *Player) bool {
	cur := s.CurrentTurn()
	return s.Phase == PhaseTurn && cur != nil && p.JoinedTurn > 0 && p.JoinedTurn == cur.Number
}

func (s *State) clearSitOut() {
	for _, p := range s.Players {
		p.JoinedTurn = 0
	}
}

// ---------- players & teams ----------

func (s *State) Join(id, nick string) error {
	for _, p := range s.Players {
		if p.ID != id && strings.EqualFold(p.Nick, nick) {
			return errors.New("Someone in there already has that name")
		}
	}
	if p := s.player(id); p != nil {
		p.Nick = nick
		return nil
	}
	if len(s.Players) >= maxPlayers {
		return errors.New("That room is full")
	}
	team := TeamRock
	if len(s.teamPlayers(TeamTusk)) < len(s.teamPlayers(TeamRock)) {
		team = TeamTusk
	}
	joinedTurn := 0
	if s.Phase == PhaseTurn {
		if cur := s.CurrentTurn(); cur != nil {
			joinedTurn = cur.Number
		}
	}
	p := &Player{
		ID:         id,
		Num:        s.num(),
		Nick:       nick,
		Team:       team,
		JoinedTurn: joinedTurn,
	}
	s.Players = append(s.Players, p)
	if s.Phase == PhaseReady {
		if cur := s.CurrentTurn(); cur != nil && cur.BardNum == 0 && p.Team == cur.Team {
			cur.BardNum, cur.BardNick = p.Num, p.Nick
		}
	}
	return nil
}

func (s *State) reassignReadyBard(cur *Turn) {
	if next := s.nextBard(cur.Team); next != nil {
		cur.BardNum, cur.BardNick = next.Num, next.Nick
	} else {
		cur.BardNum, cur.BardNick = 0, ""
	}
}

func (s *State) Leave(id string) {
	p := s.player(id)
	if p == nil {
		return
	}
	s.Players = slices.DeleteFunc(s.Players, func(x *Player) bool { return x.ID == id })
	cur := s.CurrentTurn()
	if cur == nil {
		return
	}
	if s.Phase == PhaseTurn && cur.BardNum == p.Num {
		s.finishTurn()
		return
	}
	if s.Phase == PhaseReady && cur.BardNum == p.Num {
		s.reassignReadyBard(cur)
	}
}

func (s *State) SetTeam(me *Player, team Team) error {
	if !s.CanSwitchTeam() {
		return ErrPhase
	}
	if team != TeamRock && team != TeamTusk {
		return ErrBadChoice
	}
	if me.Team == team {
		return nil
	}
	me.Team = team
	if s.Phase == PhaseReady {
		if cur := s.CurrentTurn(); cur != nil {
			if cur.BardNum == me.Num && me.Team != cur.Team {
				s.reassignReadyBard(cur)
			} else if cur.BardNum == 0 && me.Team == cur.Team {
				cur.BardNum, cur.BardNick = me.Num, me.Nick
			}
		}
	}
	return nil
}

func (s *State) ShuffleTeams(rng *rand.Rand) error {
	if s.Phase != PhaseLobby {
		return ErrPhase
	}
	perm := rng.Perm(len(s.Players))
	half := len(perm) / 2
	for i, idx := range perm {
		if i < half {
			s.Players[idx].Team = TeamRock
		} else {
			s.Players[idx].Team = TeamTusk
		}
	}
	return nil
}

// ---------- game flow ----------

func (s *State) StartGame(rng *rand.Rand) error {
	if s.Phase != PhaseLobby {
		return ErrStale
	}
	if !s.CanStart() {
		return ErrFewPlayers
	}
	s.Turns = nil
	s.Deadline = 0
	s.LastEvent = LastEvent{}
	s.LastBardNum = map[Team]int{}
	s.clearSitOut()
	startTeam := TeamRock
	if rng.IntN(2) == 1 {
		startTeam = TeamTusk
	}
	s.beginReady(startTeam)
	return nil
}

// nextBard picks the next player on team in join order (ascending Num) after
// LastBardNum[team], wrapping around so late joiners and leavers are handled fairly.
func (s *State) nextBard(team Team) *Player {
	ps := s.teamPlayers(team)
	if len(ps) == 0 {
		return nil
	}
	last := 0
	if s.LastBardNum != nil {
		last = s.LastBardNum[team]
	}
	for _, p := range ps {
		if p.Num > last {
			return p
		}
	}
	return ps[0]
}

func (s *State) beginReady(team Team) {
	t := Turn{
		Number: len(s.Turns) + 1,
		Team:   team,
	}
	if b := s.nextBard(team); b != nil {
		t.BardNum, t.BardNick = b.Num, b.Nick
	}
	s.Turns = append(s.Turns, t)
	s.Phase = PhaseReady
	s.Deadline = 0
}

func (s *State) ClaimBard(me *Player) error {
	if s.Phase != PhaseReady {
		return ErrStale
	}
	cur := s.CurrentTurn()
	if cur == nil || me.Team != cur.Team {
		return ErrWrongTeam
	}
	cur.BardNum, cur.BardNick = me.Num, me.Nick
	return nil
}

func (s *State) StartTurn(me *Player, turnNum int, rng *rand.Rand, nowMs int64) error {
	cur := s.CurrentTurn()
	if s.Phase != PhaseReady || cur == nil || cur.Number != turnNum {
		return ErrStale
	}
	if me.Num != cur.BardNum {
		return ErrNotBard
	}
	if s.LastBardNum == nil {
		s.LastBardNum = map[Team]int{}
	}
	s.LastBardNum[cur.Team] = cur.BardNum
	cur.CardIndex = 0
	cur.EasyMarked = false
	cur.ActiveCard = s.drawCard(rng)
	s.LastEvent = LastEvent{}
	s.Deadline = nowMs + int64(s.Settings.TurnSec)*1000
	s.Phase = PhaseTurn
	return nil
}

func (s *State) drawCard(rng *rand.Rand) Card {
	if len(deck) == 0 {
		return Card{}
	}
	if len(s.DeckOrder) != len(deck) || s.DeckPos < 0 || s.DeckPos >= len(s.DeckOrder) {
		s.DeckOrder = rng.Perm(len(deck))
		s.DeckPos = 0
	}
	idx := s.DeckOrder[s.DeckPos]
	if idx < 0 || idx >= len(deck) {
		s.DeckOrder = rng.Perm(len(deck))
		s.DeckPos = 0
		idx = s.DeckOrder[0]
	}
	s.DeckPos++
	return deck[idx]
}

// ---------- text ----------

func cleanText(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		s = strings.TrimSpace(string(r[:max]))
	}
	return s
}
