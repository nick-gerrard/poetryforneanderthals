package main

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"
)

const (
	lobbyMaxAge = 30 * time.Minute
	lobbyLimit  = 20
)

// ---------- getting into a room ----------

func (a *App) home(w http.ResponseWriter, r *http.Request) {
	a.render(w, http.StatusOK, "home.html", pageData{AssetV: a.assetV, Nick: savedNick(r)})
}

func (a *App) homeError(w http.ResponseWriter, status int, nick, code, msg string) {
	a.render(w, status, "home.html", pageData{AssetV: a.assetV, Nick: nick, Code: code, Error: msg})
}

func (a *App) lobby(w http.ResponseWriter, r *http.Request) {
	rooms, err := a.store.PublicRooms(r.Context(), a.now().Add(-lobbyMaxAge).Unix(), lobbyLimit)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.render(w, http.StatusOK, "rooms", buildLobby(rooms))
}

func (a *App) create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	nick, err := cleanNick(r.FormValue("nickname"))
	if err != nil {
		a.homeError(w, http.StatusBadRequest, "", "", err.Error())
		return
	}
	if !a.createLimiter.Allow(clientIP(r)) {
		a.homeError(w, http.StatusTooManyRequests, nick, "", "Too many rooms created recently. Please wait a few minutes.")
		return
	}
	st := NewState()
	if err := st.Join(ensurePlayerID(w, r), nick); err != nil {
		a.fail(w, r, err)
		return
	}
	for range 10 {
		code := newCode()
		err := a.store.CreateRoom(r.Context(), code, st, r.FormValue("public") == "1")
		switch {
		case isUniqueViolation(err):
			continue
		case errors.Is(err, ErrTooManyRooms):
			a.homeError(w, http.StatusServiceUnavailable, nick, "", "Too many active rooms right now. Please try again later.")
		case err != nil:
			a.fail(w, r, err)
		default:
			rememberNick(w, r, nick)
			http.Redirect(w, r, "/r/"+code, http.StatusSeeOther)
		}
		return
	}
	a.fail(w, r, errors.New("could not allocate a room code"))
}

func (a *App) joinByCode(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	code := normCode(r.FormValue("code"))
	a.join(w, r, code, func(status int, nick, msg string) { a.homeError(w, status, nick, code, msg) })
}

func (a *App) joinRoom(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	code := normCode(r.PathValue("code"))
	a.join(w, r, code, func(status int, nick, msg string) {
		a.render(w, status, "join.html", pageData{AssetV: a.assetV, Code: code, Nick: nick, Error: msg})
	})
}

func (a *App) join(w http.ResponseWriter, r *http.Request, code string, showErr func(status int, nick, msg string)) {
	nick, err := cleanNick(r.FormValue("nickname"))
	if err != nil {
		showErr(http.StatusBadRequest, "", err.Error())
		return
	}
	id := ensurePlayerID(w, r)
	a.expire(r.Context(), code)
	err = a.store.Mutate(r.Context(), code, func(rm *Room) error {
		if err := rm.State.Join(id, nick); err != nil {
			return &httpError{http.StatusConflict, err.Error()}
		}
		return nil
	})
	var he *httpError
	switch {
	case errors.Is(err, ErrRoomNotFound):
		showErr(http.StatusNotFound, nick, "No room with that code")
	case errors.As(err, &he):
		showErr(he.Status, nick, he.Msg)
	case err != nil:
		a.fail(w, r, err)
	default:
		rememberNick(w, r, nick)
		http.Redirect(w, r, "/r/"+code, http.StatusSeeOther)
	}
}

func (a *App) leave(w http.ResponseWriter, r *http.Request) {
	err := a.mutate(w, r, func(rm *Room, me *Player, _ *http.Request) error {
		rm.State.Leave(me.ID)
		return nil
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set("HX-Redirect", "/")
	w.WriteHeader(http.StatusNoContent)
}

// ---------- viewing ----------

func (a *App) room(w http.ResponseWriter, r *http.Request) {
	code := normCode(r.PathValue("code"))
	a.expire(r.Context(), code)
	rm, err := a.store.Room(r.Context(), code)
	if errors.Is(err, ErrRoomNotFound) {
		a.homeError(w, http.StatusNotFound, savedNick(r), "", "No room with that code")
		return
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	v := buildView(rm, playerID(r), a.assetV, a.nowMs())
	if v == nil {
		a.render(w, http.StatusOK, "join.html", pageData{AssetV: a.assetV, Code: code, Nick: savedNick(r)})
		return
	}
	a.render(w, http.StatusOK, "room.html", v)
}

// state is polled by every open page; 204 means nothing changed.
func (a *App) state(w http.ResponseWriter, r *http.Request) {
	code := normCode(r.PathValue("code"))
	a.expire(r.Context(), code)
	ver, _, err := a.store.Peek(r.Context(), code)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if r.URL.Query().Get("v") == strconv.FormatInt(ver, 10) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	a.fragment(w, r, code, playerID(r))
}

// ---------- lobby ----------

func (a *App) doSettings(rm *Room, _ *Player, r *http.Request) error {
	if rm.State.Phase != PhaseLobby {
		return ErrPhase
	}
	set := func(name string, choices []int, dst *int) error {
		raw := r.PostFormValue(name)
		if raw == "" {
			return nil
		}
		n, err := strconv.Atoi(raw)
		if err != nil || !slices.Contains(choices, n) {
			return ErrBadChoice
		}
		*dst = n
		return nil
	}
	if v := r.PostFormValue("public"); v != "" {
		rm.Public = v == "1"
	}
	st := &rm.State.Settings
	return errors.Join(
		set("turn_sec", turnSecChoices, &st.TurnSec),
		set("turns_per_team", turnsPerTeamChoices, &st.TurnsPerTeam),
		set("oops_cost", oopsCostChoices, &st.OopsCost),
	)
}

func (a *App) doTeam(rm *Room, me *Player, r *http.Request) error {
	return rm.State.SetTeam(me, Team(r.PostFormValue("team")))
}

func (a *App) doShuffle(rm *Room, _ *Player, _ *http.Request) error {
	return rm.State.ShuffleTeams(newRNG())
}

func (a *App) doStart(rm *Room, _ *Player, _ *http.Request) error {
	return rm.State.StartGame(newRNG())
}

// ---------- ready & turn ----------

func (a *App) doClaimBard(rm *Room, me *Player, _ *http.Request) error {
	return rm.State.ClaimBard(me)
}

func (a *App) doStartTurn(rm *Room, me *Player, r *http.Request) error {
	return rm.State.StartTurn(me, formInt(r, "turn"), newRNG(), a.nowMs())
}

func (a *App) doEasy(rm *Room, me *Player, r *http.Request) error {
	return rm.State.MarkEasy(me, formInt(r, "turn"), formInt(r, "card"))
}

func (a *App) doHard(rm *Room, me *Player, r *http.Request) error {
	return rm.State.ScoreHard(me, formInt(r, "turn"), formInt(r, "card"), newRNG())
}

func (a *App) doNextCard(rm *Room, me *Player, r *http.Request) error {
	return rm.State.NextCard(me, formInt(r, "turn"), formInt(r, "card"), newRNG())
}

func (a *App) doBonk(rm *Room, me *Player, r *http.Request) error {
	return rm.State.Bonk(me, formInt(r, "turn"), formInt(r, "card"), newRNG())
}

// ---------- recap & over ----------

func (a *App) doCorrect(rm *Room, _ *Player, r *http.Request) error {
	return rm.State.CorrectOutcome(formInt(r, "turn"), formInt(r, "idx"), r.PostFormValue("outcome"))
}

func (a *App) doNextTurn(rm *Room, _ *Player, r *http.Request) error {
	return rm.State.NextTurn(formInt(r, "turn"))
}

func (a *App) doPlayAgain(rm *Room, _ *Player, _ *http.Request) error {
	return rm.State.PlayAgain(newRNG())
}

func (a *App) doEndGame(rm *Room, _ *Player, _ *http.Request) error {
	if rm.State.Phase == PhaseLobby {
		return ErrStale
	}
	rm.State.EndGame()
	return nil
}

func formInt(r *http.Request, name string) int {
	n, err := strconv.Atoi(r.PostFormValue(name))
	if err != nil {
		return -1
	}
	return n
}
