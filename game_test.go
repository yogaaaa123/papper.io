package main

import (
	"testing"
)

func newTestClient(g *Game, name string) *Client {
	c := &Client{game: g, send: make(chan []byte, 64), done: make(chan struct{})}
	g.Join(c, name)
	return c
}

func findPlayer(g *Game, name string) *Player {
	for _, p := range g.players {
		if p.Name == name {
			return p
		}
	}
	return nil
}

func TestCaptureLoop(t *testing.T) {
	g := NewGame()
	c := newTestClient(g, "tester")
	p := findPlayer(g, "tester")
	// place player in a clear area with a 3x3 territory at (50..52, 50..52)
	for i := range g.grid {
		g.grid[i] = 0
	}
	p.Slot = p.Slot
	for dy := 0; dy < 3; dy++ {
		for dx := 0; dx < 3; dx++ {
			g.setCell((50+dy)*GridW+(50+dx), int8(p.Slot))
		}
	}
	p.Territory = 9
	p.X, p.Y = 51.5, 51.5
	p.CellX, p.CellY = 51, 51
	p.Dir = 0
	p.PendingDir = -1
	p.Started = true
	p.Trail = nil
	p.TrailSet = make(map[Cell]struct{})

	// Drive: out right, down, left, up back into territory.
	// Use direct ticks with controlled direction changes.
	runTicks := func(n int) {
		for i := 0; i < n; i++ {
			g.Tick()
		}
	}
	p.Dir = 0 // right
	runTicks(6) // ~3.6 cells right -> x ~55.1
	if p.X < 54.5 {
		t.Fatalf("expected to move right, x=%v", p.X)
	}
	p.Dir = 1 // down
	runTicks(5) // ~3 cells down
	p.Dir = 2 // left
	runTicks(7) // ~4.2 cells left
	// move up until re-entering own territory row y<=52
	p.Dir = 3
	for i := 0; i < 20 && p.Territory <= 9; i++ {
		g.Tick()
	}

	if !p.Alive {
		t.Fatalf("player died unexpectedly")
	}
	if p.Territory <= 9 {
		t.Fatalf("expected territory to grow after closing loop, got %d", p.Territory)
	}
	if len(p.Trail) != 0 {
		t.Fatalf("expected trail cleared right after capture, got %d cells", len(p.Trail))
	}
	_ = c
}

func TestKillByCuttingTrail(t *testing.T) {
	g := NewGame()
	_ = newTestClient(g, "victim")
	_ = newTestClient(g, "cutter")
	v := findPlayer(g, "victim")
	cu := findPlayer(g, "cutter")

	for i := range g.grid {
		g.grid[i] = 0
	}
	for dy := 0; dy < 3; dy++ {
		for dx := 0; dx < 3; dx++ {
			g.setCell((20+dy)*GridW+(20+dx), int8(v.Slot))
		}
	}
	v.X, v.Y = 21.5, 22.5
	v.CellX, v.CellY = 21, 22
	v.Alive = true
	v.Started = true
	v.Trail = nil
	v.TrailSet = make(map[Cell]struct{})
	v.Dir = 1 // down, leave territory

	cu.X, cu.Y = 21.5, 30.5
	cu.CellX, cu.CellY = 21, 30
	cu.Alive = true
	cu.Started = true
	cu.Trail = nil
	cu.TrailSet = make(map[Cell]struct{})
	cu.Dir = 3 // up into victim's trail

	g.Tick()
	if !v.Alive {
		// victim may have just left territory; should still be alive
		t.Fatalf("victim should be alive right after leaving")
	}
	if len(v.Trail) == 0 {
		t.Fatalf("victim should have trail")
	}
	// place cutter directly above victim trail cell and step into it
	trailCell := v.Trail[0]
	cu.X, cu.Y = float64(trailCell.X)+0.5, float64(trailCell.Y)-0.5
	cu.CellX, cu.CellY = trailCell.X, trailCell.Y-1
	cu.Dir = 1 // down into trail
	g.Tick()
	if v.Alive {
		t.Fatalf("victim should be dead after trail cut")
	}
	if !cu.Alive {
		t.Fatalf("cutter should survive")
	}
	if len(v.Trail) != 0 {
		t.Fatalf("victim trail should be cleared")
	}
}

func TestSelfTrailCollision(t *testing.T) {
	g := NewGame()
	_ = newTestClient(g, "self")
	p := findPlayer(g, "self")
	for i := range g.grid {
		g.grid[i] = 0
	}
	for dy := 0; dy < 3; dy++ {
		for dx := 0; dx < 3; dx++ {
			g.setCell((40+dy)*GridW+(40+dx), int8(p.Slot))
		}
	}
	p.X, p.Y = 41.5, 41.5
	p.CellX, p.CellY = 41, 41
	p.Alive = true
	p.Started = true
	p.Trail = nil
	p.TrailSet = make(map[Cell]struct{})
	// create trail cells around a path
	for _, cell := range []Cell{{42, 41}, {43, 41}, {44, 41}} {
		p.Trail = append(p.Trail, cell)
		p.TrailSet[cell] = struct{}{}
	}
	p.Dir = 0
	p.X, p.Y = 44.5, 41.5
	p.CellX, p.CellY = 44, 41
	// force entering own trail cell by moving right then back... simpler: place next to trail and move into it
	p.X, p.Y = 43.5, 40.5
	p.CellX, p.CellY = 43, 40
	p.Dir = 3 // moves up out; instead set dir down into (43,41) which is own trail
	p.Dir = 1
	g.Tick()
	if p.Alive {
		t.Fatalf("player should die entering own trail")
	}
}

func TestRespawn(t *testing.T) {
	g := NewGame()
	_ = newTestClient(g, "resp")
	p := findPlayer(g, "resp")
	p.Alive = false
	p.RespawnAt = p.RespawnAt.Add(-1)
	p.Trail = nil
	p.TrailSet = make(map[Cell]struct{})
	g.Tick()
	if !p.Alive {
		t.Fatalf("player should respawn after delay")
	}
	if p.Territory == 0 {
		t.Fatalf("expected territory preserved on respawn")
	}
}
