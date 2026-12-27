# Poetry for Neanderthals

A two-team phone party game: get your team to say the word, using only one-syllable words. Teams **Rock** and **Tusk** take turns sending up a **Bard** while the other team watches for slip-ups and bonks them. Go, htmx and SQLite, no accounts.

## How a game goes

1. **Lobby.** Create a room and share the link. Pick Rock or Tusk (or shuffle teams) and choose the turn timer, turns per team, and oops cost. At least 2 players per team are needed to start.
2. **Ready.** Teams alternate, starting at random. The Bard rotates in join order, or a teammate can tap "I will be the bard". Only the Bard starts the clock.
3. **Turn.** Each card has an **Easy** (1 pt) and **Hard** (3 pts) phrase. The Bard can mark Easy (staying on the card to push for 3), score Hard (+3, next card), or move to the next card (banking +1 if Easy was marked, else skipping for the oops cost). The opposing team also sees the card and can **Bonk** to cancel it for the oops cost. The Bard's teammates never see the current card's words except Easy once marked.
4. **Recap.** Every card of the turn is shown with its outcome; any player can adjust an outcome (+3 / +1 / 0 / oops) to settle disputes before moving to the next turn.
5. **Over.** After both teams finish all turns, see the winner (or tie), best single turn, best bard, and most bonks given. "Play again" keeps players, teams, settings, and deck progress.

There is no host: anyone in the room can change settings, start, correct recap outcomes, or end the game.

## Run and test

```sh
go run .            # http://127.0.0.1:8080
go vet ./... && go test ./...
```

- `NEANDER_ADDR`: listen address (default `127.0.0.1:8080`)
- `NEANDER_DB`: SQLite path (default `neanderthals.db`)

`deploy.toml` deploys through Roost once CI passes on `main`.

## Request flow & where the rules live

- `game.go` and `turn.go`: pure game rules and state transitions on `State` (no database or HTTP).
- `cards.go`: the card deck (`type Card struct{ Easy, Hard string }`, `var deck`).
- `db.go`: SQLite store with one JSON row per room; `Mutate` runs every change inside a single write transaction.
- `view.go`: `buildView` projects `State` into one player's `RoomView` and enforces card secrecy.
- `routes.go`, `http_helpers.go`, `handlers.go`: HTTP routes, cookies, CSRF, CSP, rate limiting, server-side `expire`, and htmx polling (`/r/{code}/state?v=version`, returning `204` when unchanged).
- `templates/`: `base.html`, `home.html`, `join.html`, `room.html`, `rooms.html`, `game.html`, and one partial per phase (`phase_lobby.html`, `phase_ready.html`, `phase_turn.html`, `phase_recap.html`, `phase_over.html`).
- `static/`: `cave.css` (theme, cave atmosphere, home/join), `lobby.css` (lobby cave walls, rules, ready), `turn.css` (scoreboard, burning torch clock, stone slab, club), `recap.css` (recap slabs & end-of-game celebration), `fx.css` (event overlays & screen shake), `sound.js` (WebAudio synth & mute), `torch.js` (pointer/tilt torchlight, countdown, Wake Lock), `events.js` (event animations, card lockout, tally, embers), `app.js` (htmx lifecycle & UI wiring), `htmx.min.js`, `favicon.svg`, `art/` (cave SVG paintings & textures), and `fonts/` (self-hosted OFL display font).
