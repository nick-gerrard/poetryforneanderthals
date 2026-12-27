package main

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

type client struct {
	t  *testing.T
	hc *http.Client
}

type handlerTransport struct{ h http.Handler }

func (ht handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	ht.h.ServeHTTP(rec, r)
	return rec.Result(), nil
}

const base = "http://pfn.test"

func newClient(t *testing.T, h http.Handler) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t, &http.Client{
		Transport:     handlerTransport{h},
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *client) do(method, path, origin string, kv ...string) (int, string, http.Header) {
	c.t.Helper()
	form := url.Values{}
	for i := 0; i < len(kv); i += 2 {
		form.Set(kv[i], kv[i+1])
	}
	req, _ := http.NewRequest(method, base+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", origin)
	resp, err := c.hc.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header
}

func (c *client) post(want int, path string, kv ...string) string {
	c.t.Helper()
	code, body, _ := c.do("POST", path, base, kv...)
	if code != want {
		c.t.Fatalf("POST %s = %d, want %d: %s", path, code, want, body)
	}
	return body
}

func (c *client) get(want int, path string) string {
	c.t.Helper()
	code, body, _ := c.do("GET", path, base)
	if code != want {
		c.t.Fatalf("GET %s = %d, want %d: %s", path, code, want, body)
	}
	return body
}

func (c *client) pid() string {
	u, _ := url.Parse(base)
	for _, ck := range c.hc.Jar.Cookies(u) {
		if ck.Name == cookiePlayer {
			return ck.Value
		}
	}
	return ""
}

var versionRe = regexp.MustCompile(`state\?v=(\d+)`)

// fourPlayers sets up a room with 4 players: Ann & Cat on Rock, Bob & Dan on Tusk.
func fourPlayers(t *testing.T) (*App, http.Handler, map[string]*client, string) {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	app, err := NewApp(store)
	if err != nil {
		t.Fatal(err)
	}
	h := app.Routes()
	ann, bob, cat, dan := newClient(t, h), newClient(t, h), newClient(t, h), newClient(t, h)
	_, _, hdr := ann.do("POST", "/create", base, "nickname", "Ann", "public", "1")
	room := hdr.Get("Location")
	if !strings.HasPrefix(room, "/r/") {
		t.Fatalf("create redirected to %q", room)
	}
	bob.post(http.StatusSeeOther, room+"/join", "nickname", "Bob")
	cat.post(http.StatusSeeOther, room+"/join", "nickname", "Cat")
	dan.post(http.StatusSeeOther, room+"/join", "nickname", "Dan")
	return app, h, map[string]*client{"Ann": ann, "Bob": bob, "Cat": cat, "Dan": dan}, room
}

func findRoles(t *testing.T, app *App, code string, clients map[string]*client) (bard, mate, opp *client, card Card) {
	t.Helper()
	rm, err := app.store.Room(t.Context(), code)
	if err != nil {
		t.Fatal(err)
	}
	cur := rm.State.CurrentTurn()
	for _, p := range rm.State.Players {
		c := clients[p.Nick]
		switch {
		case p.Num == cur.BardNum:
			bard = c
		case p.Team == cur.Team:
			mate = c
		default:
			opp = c
		}
	}
	return bard, mate, opp, cur.ActiveCard
}

// TestTeammateNeverSeesCurrentCardWords verifies the core secrecy invariant:
// during a turn, a Bard's teammate never receives the current card's words from
// the room page, /state, or any POST response, while both the Bard and an
// opponent do. Once Easy is marked, the teammate sees Easy only (never Hard).
func TestTeammateNeverSeesCurrentCardWords(t *testing.T) {
	app, h, clients, room := fourPlayers(t)
	code := room[3:]
	clients["Ann"].post(200, room+"/start")
	bard, mate, opp, _ := findRoles(t, app, code, clients)

	bard.post(200, room+"/go", "turn", "1")
	_, _, _, card := findRoles(t, app, code, clients)
	if card.Easy == "" || card.Hard == "" {
		t.Fatalf("expected active card, got %+v", card)
	}

	// Both Bard and opponent see both Easy and Hard.
	for name, c := range map[string]*client{"bard": bard, "opponent": opp} {
		for _, path := range []string{room, room + "/state?v=0"} {
			body := c.get(200, path)
			if !strings.Contains(body, card.Easy) || !strings.Contains(body, card.Hard) {
				t.Fatalf("%s should see both %q and %q on %s", name, card.Easy, card.Hard, path)
			}
		}
	}

	// Teammate must NEVER see Easy or Hard before Easy is marked, across GET and POST.
	for _, path := range []string{room, room + "/state?v=0"} {
		body := mate.get(200, path)
		if strings.Contains(body, card.Easy) || strings.Contains(body, card.Hard) {
			t.Fatalf("teammate leaked card words on GET %s", path)
		}
	}
	// Check POST responses to teammate (stale/forbidden/no-op actions).
	postChecks := []struct {
		path string
		kv   []string
	}{
		{room + "/easy", []string{"turn", "1", "card", "0"}},
		{room + "/hard", []string{"turn", "1", "card", "0"}},
		{room + "/next", []string{"turn", "1", "card", "0"}},
		{room + "/bonk", []string{"turn", "1", "card", "0"}},
		{room + "/easy", []string{"turn", "1", "card", "99"}}, // stale -> 200 fragment
		{room + "/team", []string{"team", "tusk"}},            // forbidden/conflict in turn
		{room + "/next-turn", []string{"turn", "1"}},          // stale -> 200 fragment
	}
	for _, tc := range postChecks {
		_, body, _ := mate.do("POST", tc.path, base, tc.kv...)
		if strings.Contains(body, card.Easy) || strings.Contains(body, card.Hard) {
			t.Fatalf("teammate leaked card words on POST %s: %s", tc.path, body)
		}
	}

	// Mid-game joiner who lands on the Bard's team also cannot switch teams or see the card.
	rm, _ := app.store.Room(t.Context(), code)
	curTeam := rm.State.CurrentTurn().Team
	late1 := newClient(t, h)
	late1.post(http.StatusSeeOther, room+"/join", "nickname", "Eve")
	late2 := newClient(t, h)
	late2.post(http.StatusSeeOther, room+"/join", "nickname", "Fay")
	rm, _ = app.store.Room(t.Context(), code)
	var lateMate *client
	for _, p := range rm.State.Players {
		if p.Nick == "Eve" && p.Team == curTeam {
			lateMate = late1
		}
		if p.Nick == "Fay" && p.Team == curTeam {
			lateMate = late2
		}
	}
	if lateMate != nil {
		lateMate.post(409, room+"/team", "team", string(curTeam.Other()))
		body := lateMate.get(200, room)
		if strings.Contains(body, card.Easy) || strings.Contains(body, card.Hard) {
			t.Fatalf("late joiner on bard team leaked card words")
		}
	}

	// Once Bard marks Easy, teammate sees Easy but STILL NEVER sees Hard.
	bard.post(200, room+"/easy", "turn", "1", "card", "0")
	for _, path := range []string{room, room + "/state?v=0"} {
		body := mate.get(200, path)
		if !strings.Contains(body, card.Easy) {
			t.Fatalf("teammate should see Easy %q once marked on %s", card.Easy, path)
		}
		if strings.Contains(body, card.Hard) {
			t.Fatalf("teammate leaked Hard %q after Easy marked on %s", card.Hard, path)
		}
	}
}

func TestPollingTimerAndAccess(t *testing.T) {
	app, h, clients, room := fourPlayers(t)
	now := time.Now()
	app.now = func() time.Time { return now }
	ann := clients["Ann"]

	// Health check works.
	if body := ann.get(200, "/healthz"); body != "ok" {
		t.Fatalf("/healthz = %q", body)
	}

	// Polling returns 204 when version matches, and slower interval outside a turn.
	page := ann.get(200, room)
	if !strings.Contains(page, "every 2500ms") {
		t.Fatal("expected slower polling outside turn")
	}
	ver := versionRe.FindStringSubmatch(page)[1]
	ann.get(204, room+"/state?v="+ver)

	// Settings validation.
	ann.post(200, room+"/settings", "turn_sec", "60", "turns_per_team", "2", "oops_cost", "1")
	ann.post(400, room+"/settings", "turn_sec", "45")

	// Start game and start turn -> polling speeds up to 1000ms.
	ann.post(200, room+"/start")
	bard, _, _, _ := findRoles(t, app, room[3:], clients)
	turnBody := bard.post(200, room+"/go", "turn", "1")
	if !strings.Contains(turnBody, "every 1000ms") {
		t.Fatal("expected ~1s polling during turn")
	}

	// Server expires turn at deadline.
	now = now.Add(60 * time.Second)
	recapBody := ann.get(200, room+"/state?v=0")
	if !strings.Contains(recapBody, `data-phase="recap"`) {
		t.Fatalf("expected recap after deadline, got %s", recapBody)
	}

	// Access & security checks: outsider, CSRF, Player.ID not leaked, End game.
	out := newClient(t, h)
	out.post(403, room+"/end")
	if body := out.get(200, room); strings.Contains(body, "Ann") {
		t.Fatal("outsider should only see join page")
	}
	if code, _, _ := ann.do("POST", room+"/end", "http://evil.test"); code != 403 {
		t.Fatalf("cross-site POST = %d, want 403", code)
	}
	if strings.Contains(ann.get(200, room), ann.pid()) {
		t.Fatal("player cookie ID leaked in HTML")
	}
	endBody := ann.post(200, room+"/end")
	if !strings.Contains(endBody, `data-phase="lobby"`) {
		t.Fatalf("end game should return to lobby, got %s", endBody)
	}
}

func TestLeaveAndRejoinMidTurnNoLeak(t *testing.T) {
	app, h, clients, room := fourPlayers(t)
	code := room[3:]
	now := time.Now()
	app.now = func() time.Time { return now }

	clients["Ann"].post(200, room+"/start")
	bard, mate, _, _ := findRoles(t, app, code, clients)
	bard.post(200, room+"/go", "turn", "1")

	rm, err := app.store.Room(t.Context(), code)
	if err != nil {
		t.Fatal(err)
	}
	curTeam := rm.State.CurrentTurn().Team
	card := rm.State.CurrentTurn().ActiveCard

	// Remove both opponents so a rejoining teammate is guaranteed to land on the opposing team.
	for _, p := range rm.State.Players {
		if p.Team != curTeam {
			clients[p.Nick].post(http.StatusNoContent, room+"/leave")
		}
	}

	checkSittingOut := func(label string, c *client, nick string) {
		t.Helper()
		rm, err := app.store.Room(t.Context(), code)
		if err != nil {
			t.Fatal(err)
		}
		var found *Player
		for _, p := range rm.State.Players {
			if p.Nick == nick {
				found = p
			}
		}
		if found == nil || found.Team == curTeam {
			t.Fatalf("%s: expected player %q on opposing team, got %+v", label, nick, found)
		}
		for _, path := range []string{room, room + "/state?v=0"} {
			body := c.get(200, path)
			if strings.Contains(body, card.Easy) || strings.Contains(body, card.Hard) {
				t.Fatalf("%s: leaked card words on GET %s", label, path)
			}
			if strings.Contains(body, room+"/bonk") {
				t.Fatalf("%s: bonk button shown on GET %s", label, path)
			}
		}
		// Bonk must be refused (403) and leak neither word.
		status, bonkBody, _ := c.do("POST", room+"/bonk", base, "turn", "1", "card", "0")
		if status != http.StatusForbidden {
			t.Fatalf("%s: POST /bonk = %d, want 403: %s", label, status, bonkBody)
		}
		if strings.Contains(bonkBody, card.Easy) || strings.Contains(bonkBody, card.Hard) {
			t.Fatalf("%s: leaked card words on POST /bonk", label)
		}
		// Stale POST returning a 200 fragment must also leak neither word.
		staleBody := c.post(200, room+"/easy", "turn", "1", "card", "99")
		if strings.Contains(staleBody, card.Easy) || strings.Contains(staleBody, card.Hard) {
			t.Fatalf("%s: leaked card words on stale POST", label)
		}
	}

	// 1. Leave and rejoin mid-turn with the SAME cookie.
	mate.post(http.StatusNoContent, room+"/leave")
	mate.post(http.StatusSeeOther, room+"/join", "nickname", "SameCookie")
	checkSittingOut("same-cookie rejoin", mate, "SameCookie")

	// 2. Leave and rejoin mid-turn with a NEW cookie.
	mate.post(http.StatusNoContent, room+"/leave")
	fresh := newClient(t, h)
	fresh.post(http.StatusSeeOther, room+"/join", "nickname", "NewCookie")
	checkSittingOut("new-cookie rejoin", fresh, "NewCookie")
}

func TestMidGameRebalanceHTTP(t *testing.T) {
	app, _, clients, room := fourPlayers(t)
	code := room[3:]
	now := time.Now()
	app.now = func() time.Time { return now }

	clients["Ann"].post(200, room+"/start")
	bard, _, opp, _ := findRoles(t, app, code, clients)

	// Balanced ready: no swap form, POST /team rejected with 409.
	if body := bard.get(200, room); strings.Contains(body, room+"/team") {
		t.Fatal("ready page should not show team swap when teams are balanced")
	}
	bard.post(http.StatusConflict, room+"/team", "team", "rock")

	// Opponent leaves -> short team -> ready page shows swap form, POST /team works.
	opp.post(http.StatusNoContent, room+"/leave")
	if body := bard.get(200, room); !strings.Contains(body, room+"/team") {
		t.Fatal("ready page should show team swap when a team is short")
	}

	// Start turn with short team: never allow team switch during PhaseTurn.
	bard.post(200, room+"/go", "turn", "1")
	if body := bard.get(200, room); strings.Contains(body, room+"/team") {
		t.Fatal("turn page must not show team swap")
	}
	bard.post(http.StatusConflict, room+"/team", "team", "rock")

	// Expire to recap: team is still short -> swap form shown and POST /team works.
	now = now.Add(5 * time.Minute)
	recapBody := bard.get(200, room)
	if !strings.Contains(recapBody, `data-phase="recap"`) || !strings.Contains(recapBody, room+"/team") {
		t.Fatal("recap page should show team swap when a team is short")
	}
	rm, _ := app.store.Room(t.Context(), code)
	otherTeam := rm.State.CurrentTurn().Team.Other()
	bard.post(200, room+"/team", "team", string(otherTeam))
}

func TestBuzzerRaceInMutate(t *testing.T) {
	app, _, clients, room := fourPlayers(t)
	code := room[3:]
	start := time.Unix(1_700_000_000, 0)
	app.now = func() time.Time { return start }

	clients["Ann"].post(200, room+"/start")
	bard, _, _, _ := findRoles(t, app, code, clients)
	bard.post(200, room+"/go", "turn", "1")

	rm, err := app.store.Room(t.Context(), code)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.UnixMilli(rm.State.Deadline)

	// Simulate a tap landing between expire() (1ms before deadline) and the Mutate transaction (at deadline).
	calls := 0
	app.now = func() time.Time {
		calls++
		if calls == 1 {
			return deadline.Add(-time.Millisecond)
		}
		return deadline
	}

	body := bard.post(200, room+"/hard", "turn", "1", "card", "0")
	if !strings.Contains(body, `data-phase="recap"`) {
		t.Fatalf("expected recap fragment after buzzer race, got: %s", body)
	}
	rm, err = app.store.Room(t.Context(), code)
	if err != nil {
		t.Fatal(err)
	}
	if rm.State.Phase != PhaseRecap {
		t.Fatalf("phase = %s, want recap", rm.State.Phase)
	}
	cur := rm.State.CurrentTurn()
	if len(cur.Results) != 1 || cur.Results[0].Outcome != OutcomeZero {
		t.Fatalf("expected expired card with OutcomeZero (not Hard), got %+v", cur.Results)
	}
}
