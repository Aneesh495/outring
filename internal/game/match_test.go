package game

import (
	"math"
	"testing"
)

func blankSquad(t *testing.T) *Match {
	t.Helper()
	cfg := Config{Version: 1, Group: 2, Size: 4, Preset: Rapid, MapSeed: 172403, BotStyle: "direct"}
	m, err := NewMatch(cfg, Roster(cfg, []string{"Tern", "Lark", "Nook", "Flint"}), 378, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.Storm = Storm{Initial: Circle{Vec{256, 256}, 512}, End: 1000}
	for i := range m.Players {
		p := &m.Players[i]
		p.At = Vec{234 + float64(i%2)*2, 217 + float64(i/2)*2}
		p.Y = m.World.Height(p.At)
		p.Status = Active
	}
	return m
}

func TestRevivePickupReconnectAndSpectate(t *testing.T) {
	m := blankSquad(t)
	a, b, c, d := m.Player(1), m.Player(2), m.Player(3), m.Player(4)
	b.Status, b.Energy = Down, 25
	d.Connected = false
	item := &m.Items[8]
	item.At = a.At
	for i := 1; i <= reviveTicks; i++ {
		c0 := Command{Player: a.ID, Seq: uint64(i), Revive: b.ID}
		f := Frame{}
		if i == reviveTicks {
			c0.Pick = item.ID
			f.Commands = []Command{{Player: c.ID, Seq: 1, Pick: item.ID}}
			f.Presence = []Presence{{Player: d.ID, Online: true}}
		}
		f.Commands = append(f.Commands, c0)
		m.Step(f, true)
	}
	if item.Owner != a.ID || len(c.Inventory) != 0 || b.Status != Active || a.Revives != 1 || !d.Connected {
		t.Fatalf("incorrect transaction: item=%+v players=%+v", *item, m.Players)
	}
	// Mark the scout out, then check an opposing requested viewpoint cannot
	// replace the remaining teammate or disclose a new set of contacts.
	c.Status = Out
	s := m.View(c.ID, a.ID, nil, Seal{})
	if s.Focus == nil || s.Focus.ID != d.ID {
		t.Fatalf("forged follow returned %+v", s.Focus)
	}
	d.Status = Out
	s = m.View(c.ID, a.ID, nil, Seal{})
	if s.Focus != nil || len(s.Nearby) > 0 || len(s.Loot) > 0 {
		t.Fatal("team-out spectator reveal")
	}
}

func TestStormDisclosureContainmentAndSimultaneousDraw(t *testing.T) {
	m := blankSquad(t)
	storm := Schedule(m.Config, 755)
	c := storm.Initial
	for _, p := range storm.Phases {
		before := storm.At(p.Announce - 1).Next
		if p.Center.Sub(c.Center).Len()+p.Radius > c.Radius || (before != nil && before.Announce >= p.Announce) {
			t.Fatalf("early or invalid revealed circle %+v", p)
		}
		if r := storm.At(p.Announce); r.Next == nil || *r.Next != p {
			t.Fatal("missing phase")
		}
		c = p.Circle
	}
	m.Storm = Storm{Initial: Circle{Vec{0, 0}, 0}, End: 200}
	m.Tick = TickRate - 1
	for i := range m.Players {
		m.Players[i].Energy = 1
		m.Players[i].Status = Down
	}
	m.Step(Frame{}, true)
	if m.Result == nil || m.Result.Team != 0 || m.Result.Reason != "draw" {
		t.Fatalf("draw=%+v", m.Result)
	}
}

func TestChunkCrossingAndFiniteInput(t *testing.T) {
	w := NewWorld(172403)
	for i := 1; i < Chunks; i++ {
		x := float64(i * ChunkSize)
		for z := 1.0; z < MapSize; z += 5.7 {
			if d := math.Abs(w.Height(Vec{x - 0.0001, z}) - w.Height(Vec{x + 0.0001, z})); d > .0004 {
				t.Fatalf("world seam %f at %f/%f", d, x, z)
			}
		}
	}
	m := blankSquad(t)
	p := m.Player(1)
	p.At = Vec{249, 252}
	p.Y = m.World.Height(p.At)
	old := p.At
	m.Step(Frame{Commands: []Command{{Player: 1, Seq: 1, X: math.NaN()}, {Player: 1, Seq: 2, Z: 2}}}, true)
	if p.At != old || p.Seq != 0 {
		t.Fatalf("invalid frame advanced movement: %+v", p)
	}
	for i := 1; i < 64; i++ {
		m.Step(Frame{Commands: []Command{{Player: 1, Seq: uint64(i), X: 1}}}, true)
	}
	x, _ := Cell(p.At)
	if x < 8 {
		t.Fatalf("did not cross expected boundary: %+v", p.At)
	}
	for _, c := range w.Area(p.At, 2) {
		if c.X < 0 || c.X >= Chunks || c.Z < 0 || c.Z >= Chunks || len(c.Heights) != 81 {
			t.Fatalf("malformed chunk %+v", c)
		}
	}
}

func TestPortableReplayCoordinates(t *testing.T) {
	m := blankSquad(t)
	// Linux amd64 replay witnesses exposed fused rounding on macOS arm64.
	if height := m.World.Height(Vec{291.174, 266.673}); height != 11.28847049999999 {
		t.Fatalf("portable height = %.17g", height)
	}
	if at := m.carrierAt(50).Add(m.carrierOffset(1)); at.X != 278.2111111111111 || at.Z != 252.6 {
		t.Fatalf("portable carrier = %.17g %.17g", at.X, at.Z)
	}
}
