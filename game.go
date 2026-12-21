package main

import (
	"encoding/base64"
	"encoding/json"
	"math"
	"math/rand"
	"strings"
	"sync"
	"time"
)

const (
	GridW        = 160
	GridH        = 120
	TickRate     = 20
	TickMs       = 1000 / TickRate
	Speed        = 12.0 // cells per second
	MaxSlots     = 63
	RespawnDelay = 2 * time.Second
	BaseSize     = 3
	TrailFlag    = 64
)

var palette = []string{
	"#ef4444", "#3b82f6", "#22c55e", "#eab308", "#a855f7", "#ec4899",
	"#06b6d4", "#f97316", "#84cc16", "#6366f1", "#14b8a6", "#f43f5e",
	"#0ea5e9", "#d946ef", "#facc15", "#10b981", "#f87171", "#818cf8",
}

type Cell struct{ X, Y int }

type Player struct {
	ID         uint32
	Slot       int
	Name       string
	Color      string
	X, Y       float64
	Dir        int
	PendingDir int
	Started    bool
	Alive      bool
	Trail      []Cell
	TrailSet   map[Cell]struct{}
	Territory  int
	RespawnAt  time.Time
	CellX      int
	CellY      int
}

type PlayerState struct {
	ID      uint32  `json:"id"`
	Slot    int     `json:"slot"`
	Name    string  `json:"name"`
	Color   string  `json:"color"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Dir     int     `json:"dir"`
	Alive   bool    `json:"alive"`
	Started bool    `json:"started"`
	Score   int     `json:"score"`
}

type CellDelta struct {
	X int `json:"x"`
	Y int `json:"y"`
	V int `json:"v"`
}

type StateMsg struct {
	Type    string        `json:"type"`
	Tick    uint64        `json:"tick"`
	Players []PlayerState `json:"players"`
	Cells   []CellDelta   `json:"cells"`
}

type InitMsg struct {
	Type    string        `json:"type"`
	ID      uint32        `json:"id"`
	Slot    int           `json:"slot"`
	W       int           `json:"w"`
	H       int           `json:"h"`
	Grid    string        `json:"grid"`
	Players []PlayerState `json:"players"`
	Tick    uint64        `json:"tick"`
	TickMs  int           `json:"tickMs"`
}

type ErrorMsg struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type Game struct {
	mu            sync.Mutex
	grid          []int8
	players       map[uint32]*Player
	playersBySlot map[int]*Player
	clients       map[*Client]struct{}
	nextID        uint32
	deltas        []CellDelta
	tick          uint64
}

func NewGame() *Game {
	return &Game{
		grid:          make([]int8, GridW*GridH),
		players:       make(map[uint32]*Player),
		playersBySlot: make(map[int]*Player),
		clients:       make(map[*Client]struct{}),
		nextID:        1,
		deltas:        make([]CellDelta, 0, 256),
	}
}

func dirVec(d int) (float64, float64) {
	switch d {
	case 0:
		return 1, 0
	case 1:
		return 0, 1
	case 2:
		return -1, 0
	default:
		return 0, -1
	}
}

func (g *Game) setCell(idx int, slot int8) {
	old := g.grid[idx]
	if old == slot {
		return
	}
	g.grid[idx] = slot
	if old > 0 {
		if op := g.playersBySlot[int(old)]; op != nil {
			op.Territory--
		}
	}
	if slot > 0 {
		if np := g.playersBySlot[int(slot)]; np != nil {
			np.Territory++
		}
	}
	g.deltas = append(g.deltas, CellDelta{X: idx % GridW, Y: idx / GridW, V: int(slot)})
}

func (g *Game) emitCell(x, y, v int) {
	g.deltas = append(g.deltas, CellDelta{X: x, Y: y, V: v})
}

func (g *Game) freeSlot() int {
	for s := 1; s <= MaxSlots; s++ {
		if _, ok := g.playersBySlot[s]; !ok {
			return s
		}
	}
	return 0
}

func (g *Game) cellFree(x, y int) bool {
	if x < 0 || y < 0 || x >= GridW || y >= GridH {
		return false
	}
	if g.grid[y*GridW+x] != 0 {
		return false
	}
	cell := Cell{X: x, Y: y}
	for _, p := range g.players {
		if _, ok := p.TrailSet[cell]; ok {
			return false
		}
	}
	return true
}

func (g *Game) findFreeSpawn(size int) (int, int, bool) {
	margin := 5
	maxX := GridW - margin - size
	maxY := GridH - margin - size
	if maxX <= margin || maxY <= margin {
		return 0, 0, false
	}
	for attempt := 0; attempt < 800; attempt++ {
		x := margin + rand.Intn(maxX-margin)
		y := margin + rand.Intn(maxY-margin)
		ok := true
		for dy := 0; dy < size && ok; dy++ {
			for dx := 0; dx < size; dx++ {
				if !g.cellFree(x+dx, y+dy) {
					ok = false
					break
				}
			}
		}
		if ok {
			return x, y, true
		}
	}
	return 0, 0, false
}

func (g *Game) spawnInitial(p *Player) {
	cx, cy, ok := g.findFreeSpawn(BaseSize)
	if !ok {
		cx = 5 + rand.Intn(GridW-2*5-BaseSize)
		cy = 5 + rand.Intn(GridH-2*5-BaseSize)
	}
	for dy := 0; dy < BaseSize; dy++ {
		for dx := 0; dx < BaseSize; dx++ {
			g.setCell((cy+dy)*GridW+(cx+dx), int8(p.Slot))
		}
	}
	p.X = float64(cx) + BaseSize/2.0
	p.Y = float64(cy) + BaseSize/2.0
	p.CellX = cx + BaseSize/2
	p.CellY = cy + BaseSize/2
	p.Dir = rand.Intn(4)
	p.Started = false
	p.Alive = true
}

func (g *Game) respawn(p *Player) {
	cx, cy := -1, -1
	if p.Territory > 0 {
		start := rand.Intn(GridW * GridH)
		for i := 0; i < GridW*GridH; i++ {
			idx := (start + i) % (GridW * GridH)
			if g.grid[idx] == int8(p.Slot) {
				cx, cy = idx%GridW, idx/GridW
				break
			}
		}
	}
	if cx < 0 {
		var ok bool
		cx, cy, ok = g.findFreeSpawn(1)
		if !ok {
			cx, cy = GridW/2, GridH/2
		}
	}
	p.Alive = true
	p.X = float64(cx) + 0.5
	p.Y = float64(cy) + 0.5
	p.CellX, p.CellY = cx, cy
	p.Dir = rand.Intn(4)
	p.PendingDir = -1
	p.Started = false
	p.Trail = nil
	p.TrailSet = make(map[Cell]struct{})
}

func (g *Game) kill(p *Player, reason string) {
	if !p.Alive {
		return
	}
	p.Alive = false
	for _, c := range p.Trail {
		idx := c.Y*GridW + c.X
		g.emitCell(c.X, c.Y, int(g.grid[idx]))
	}
	p.Trail = p.Trail[:0]
	p.TrailSet = make(map[Cell]struct{})
	p.RespawnAt = time.Now().Add(RespawnDelay)
}

func (g *Game) capture(p *Player) {
	wall := make([]bool, GridW*GridH)
	for i, v := range g.grid {
		if v == int8(p.Slot) {
			wall[i] = true
		}
	}
	for _, c := range p.Trail {
		wall[c.Y*GridW+c.X] = true
	}

	reach := make([]bool, GridW*GridH)
	queue := make([]int, 0, 512)
	push := func(i int) {
		if !wall[i] && !reach[i] {
			reach[i] = true
			queue = append(queue, i)
		}
	}
	for x := 0; x < GridW; x++ {
		push(x)
		push((GridH-1)*GridW + x)
	}
	for y := 0; y < GridH; y++ {
		push(y * GridW)
		push(y*GridW + GridW - 1)
	}
	for len(queue) > 0 {
		i := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		x, y := i%GridW, i/GridW
		if x > 0 {
			push(i - 1)
		}
		if x < GridW-1 {
			push(i + 1)
		}
		if y > 0 {
			push(i - GridW)
		}
		if y < GridH-1 {
			push(i + GridW)
		}
	}

	captured := make([]int, 0, 64)
	for i := 0; i < GridW*GridH; i++ {
		if !wall[i] && !reach[i] {
			captured = append(captured, i)
		}
	}

	if len(captured) > 0 {
		inCap := make(map[int]bool, len(captured))
		for _, i := range captured {
			inCap[i] = true
		}
		for _, q := range g.players {
			if q == p || !q.Alive || len(q.Trail) == 0 {
				continue
			}
			for _, c := range q.Trail {
				if inCap[c.Y*GridW+c.X] {
					g.kill(q, "terjebak")
					break
				}
			}
		}
	}

	for _, i := range captured {
		g.setCell(i, int8(p.Slot))
	}
	for _, c := range p.Trail {
		g.setCell(c.Y*GridW+c.X, int8(p.Slot))
	}
	p.Trail = p.Trail[:0]
	p.TrailSet = make(map[Cell]struct{})
}

func (g *Game) onEnterCell(p *Player, cx, cy int) {
	if cx < 0 || cy < 0 || cx >= GridW || cy >= GridH {
		g.kill(p, "dinding")
		return
	}
	idx := cy*GridW + cx
	cell := Cell{X: cx, Y: cy}
	if g.grid[idx] == int8(p.Slot) {
		if len(p.Trail) > 0 {
			g.capture(p)
		}
		return
	}
	if _, ok := p.TrailSet[cell]; ok {
		g.kill(p, "jejak sendiri")
		return
	}
	for _, q := range g.players {
		if q == p || !q.Alive {
			continue
		}
		if _, ok := q.TrailSet[cell]; ok {
			g.kill(q, "dipotong "+p.Name)
		}
	}
	p.Trail = append(p.Trail, cell)
	p.TrailSet[cell] = struct{}{}
	g.emitCell(cx, cy, TrailFlag+p.Slot)
}

func (g *Game) Tick() {
	g.mu.Lock()
	defer g.mu.Unlock()
	dt := float64(TickMs) / 1000.0
	now := time.Now()

	for _, p := range g.players {
		if !p.Alive && !now.Before(p.RespawnAt) {
			g.respawn(p)
		}
	}

	for _, p := range g.players {
		if !p.Alive || !p.Started {
			continue
		}
		if p.PendingDir >= 0 && p.PendingDir != p.Dir {
			p.Dir = p.PendingDir
			p.PendingDir = -1
		}
		dx, dy := dirVec(p.Dir)
		dist := Speed * dt
		steps := int(math.Ceil(dist))
		if steps < 1 {
			steps = 1
		}
		stepDist := dist / float64(steps)
		for s := 0; s < steps && p.Alive; s++ {
			p.X += dx * stepDist
			p.Y += dy * stepDist
			cx, cy := int(math.Floor(p.X)), int(math.Floor(p.Y))
			if cx != p.CellX || cy != p.CellY {
				p.CellX, p.CellY = cx, cy
				g.onEnterCell(p, cx, cy)
			}
		}
	}
	g.tick++
}

func (g *Game) playerStates() []PlayerState {
	out := make([]PlayerState, 0, len(g.players))
	for _, p := range g.players {
		out = append(out, PlayerState{
			ID: p.ID, Slot: p.Slot, Name: p.Name, Color: p.Color,
			X: p.X, Y: p.Y, Dir: p.Dir, Alive: p.Alive, Started: p.Started, Score: p.Territory,
		})
	}
	return out
}

func (g *Game) broadcastState() {
	g.mu.Lock()
	msg := StateMsg{
		Type:    "state",
		Tick:    g.tick,
		Players: g.playerStates(),
		Cells:   g.deltas,
	}
	data, err := json.Marshal(msg)
	g.deltas = g.deltas[:0]
	clients := make([]*Client, 0, len(g.clients))
	for c := range g.clients {
		clients = append(clients, c)
	}
	g.mu.Unlock()
	if err != nil {
		return
	}
	for _, c := range clients {
		c.trySend(data)
	}
}

func (g *Game) buildInit(p *Player) []byte {
	gb := make([]byte, GridW*GridH)
	for i, v := range g.grid {
		gb[i] = byte(v)
	}
	for _, q := range g.players {
		for _, c := range q.Trail {
			gb[c.Y*GridW+c.X] = byte(TrailFlag + q.Slot)
		}
	}
	msg := InitMsg{
		Type:    "init",
		ID:      p.ID,
		Slot:    p.Slot,
		W:       GridW,
		H:       GridH,
		Grid:    base64.StdEncoding.EncodeToString(gb),
		Players: g.playerStates(),
		Tick:    g.tick,
		TickMs:  TickMs,
	}
	data, _ := json.Marshal(msg)
	return data
}

func sanitizeName(s string) string {
	s = strings.TrimSpace(s)
	runes := make([]rune, 0, 16)
	for _, r := range s {
		if r < 32 {
			continue
		}
		runes = append(runes, r)
		if len(runes) >= 16 {
			break
		}
	}
	name := strings.TrimSpace(string(runes))
	if name == "" {
		name = "pemain"
	}
	return name
}

func (g *Game) Join(c *Client, rawName string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if c.player != nil {
		return
	}
	slot := g.freeSlot()
	if slot == 0 {
		data, _ := json.Marshal(ErrorMsg{Type: "error", Message: "Server penuh, coba lagi nanti"})
		c.trySend(data)
		return
	}
	p := &Player{
		ID:         g.nextID,
		Slot:       slot,
		Name:       sanitizeName(rawName),
		Color:      palette[(slot-1)%len(palette)],
		Alive:      true,
		PendingDir: -1,
		TrailSet:   make(map[Cell]struct{}),
	}
	g.nextID++
	g.players[p.ID] = p
	g.playersBySlot[slot] = p
	g.clients[c] = struct{}{}
	c.player = p
	g.spawnInitial(p)
	c.trySend(g.buildInit(p))
}

func (g *Game) Leave(c *Client) {
	g.mu.Lock()
	defer g.mu.Unlock()
	p := c.player
	c.player = nil
	delete(g.clients, c)
	if p == nil {
		return
	}
	for _, cell := range p.Trail {
		idx := cell.Y*GridW + cell.X
		g.emitCell(cell.X, cell.Y, int(g.grid[idx]))
	}
	p.Trail = nil
	p.TrailSet = nil
	for i, v := range g.grid {
		if v == int8(p.Slot) {
			g.setCell(i, 0)
		}
	}
	delete(g.players, p.ID)
	delete(g.playersBySlot, p.Slot)
	// re-emit trail overlays that were covered by freed cells
	for _, q := range g.players {
		for _, cell := range q.Trail {
			idx := cell.Y*GridW + cell.X
			if g.grid[idx] == 0 {
				g.emitCell(cell.X, cell.Y, TrailFlag+q.Slot)
			}
		}
	}
}

func (g *Game) HandleClientMsg(c *Client, m *ClientMsg) {
	switch m.Type {
	case "join":
		g.Join(c, m.Name)
	case "dir":
		g.mu.Lock()
		if c.player != nil && c.player.Alive {
			if m.Dir >= 0 && m.Dir <= 3 {
				if !c.player.Started {
					c.player.Started = true
					c.player.Dir = m.Dir
				} else if m.Dir != (c.player.Dir+2)%4 {
					c.player.PendingDir = m.Dir
				}
			}
		}
		g.mu.Unlock()
	}
}
