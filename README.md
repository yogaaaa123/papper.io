# Paperzone

Multiplayer territory capture game (Paper.io style) built with Go + WebSocket and HTML5 Canvas.

## Run

```bash
go build -o paperzone .
./paperzone -addr :8080
```

Open http://localhost:8080 in two browser tabs (or two devices on the same LAN) to play together.

## How to play

- Enter a name and press **Main**.
- Press **WASD / arrow keys** (or swipe on mobile) to start moving.
- Leave your territory to draw a trail. When the trail reconnects with your own territory, everything inside the loop becomes yours.
- Cut an opponent's trail to kill them. Don't let anyone cut yours, and don't cross your own trail.
- When you die, you respawn automatically after 2 seconds.

## Architecture

- `main.go` - HTTP server, WebSocket endpoints, client read/write pumps, 20 Hz game loop.
- `game.go` - server-authoritative game state: grid (160x120), trails, flood-fill capture, respawn, deltas broadcast.
- `index.html` - canvas frontend: renders the grid via an offscreen 1px-per-cell canvas, interpolates player positions, leaderboard, keyboard and touch input.
- `game_test.go` - unit tests for capture, trail cutting, self-collision and respawn.
- `test_ws.mjs` - WebSocket integration test (two simulated players).
- `cdp_test.mjs` - headless Chrome end-to-end test with screenshots.

## Notes

- State is broadcast as deltas (changed cells only) to keep bandwidth low.
- Frontend downloads the full grid once on join (`init`), then applies deltas.
- Max 63 concurrent players (slot-based colors).
