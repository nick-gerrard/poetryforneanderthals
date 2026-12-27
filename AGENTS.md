# Contributor guide

One Go package, modelled on `scattergories` (rooms as JSON in SQLite, `Mutate`, `buildView`, htmx polling) and `deaddrop` (two-team play, client countdown).

- `game.go`, `turn.go`: all game rules, pure functions on `State`. No database or HTTP.
- `cards.go`: `type Card struct{ Easy, Hard string }` and `var deck = []Card{...}`.
- `db.go`: one row per room, with `State` as JSON. `Mutate` is the only way to change a room.
- `view.go`: `buildView` decides what one player is allowed to see.
- `routes.go`, `http_helpers.go`, `handlers.go`: HTTP, cookies, CSRF, CSP, rate limiting, and `expire`.

## Things to keep true

- **Never leak the current card to the Bard's teammates.** Only `buildView` populates `CardEasy` and `CardHard`. Teammates must never receive `CardHard`, and only receive `CardEasy` once `EasyMarked` is true. `LastEvent` must leave `Hard` empty on `EventEasy`.
- **No team switching during a turn (or mid-game).** Team changes are restricted to `PhaseLobby` so a player can never switch sides to peek at a card.
- **Scores are always derived from recorded outcomes.** Never maintain a separate running score counter; `TeamScore`, `TurnPoints`, and end-of-game awards derive from `State.Turns`.
- **Stale and duplicate posts are harmless no-ops.** Card actions post `turn` + `card`; recap/start actions post `turn`. Stale posts return `ErrStale` -> `errNoChange` (HTTP 200 with current fragment).
- **The server owns the clock.** Every poll and action calls `expire`. Templates send remaining ms (`data-remaining-ms`), and `app.js` ticks locally without resetting on redraws.
- **`Player.ID` is the secret login cookie.** Never render it; use `Player.Num`.
- **`State` is stored as JSON:** new fields must work when missing from an old row.
- **No inline styles or scripts** (blocked by CSP). Design for a 390px phone first.
