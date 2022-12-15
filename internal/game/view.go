package game

import (
	"slices"
)

const entityBudget = 28

type Contact struct {
	ID     ID      `json:"id"`
	Name   string  `json:"name"`
	Team   int     `json:"team"`
	At     Vec     `json:"at"`
	Y      float64 `json:"y"`
	Yaw    float64 `json:"yaw"`
	Status Status  `json:"status"`
	Bot    bool    `json:"bot"`
}

type Snapshot struct {
	Tick   int       `json:"tick"`
	Self   Player    `json:"self"`
	Focus  *Contact  `json:"focus,omitempty"`
	Nearby []Contact `json:"nearby"`
	Loot   []Item    `json:"loot"`
	Pack   []Item    `json:"pack"`
	Storm  StormView `json:"storm"`
	Ping   *Ping     `json:"ping,omitempty"`
	Alive  int       `json:"alive"`
	Teams  int       `json:"teams"`
	Result *Result   `json:"result,omitempty"`
	Events []Event   `json:"events"`
	Seal   Seal      `json:"seal"`
}

type AreaIndex struct {
	players [Chunks * Chunks][]ID
	loot    [Chunks * Chunks][]ID
}

func cellIndex(p Vec) int { x, z := Cell(p); return z*Chunks + x }

func (m *Match) Index() *AreaIndex {
	idx := &AreaIndex{}
	for i := range m.Players {
		p := &m.Players[i]
		if p.Status != Out {
			cell := cellIndex(p.At)
			idx.players[cell] = append(idx.players[cell], p.ID)
		}
	}
	for i := range m.Items {
		item := &m.Items[i]
		if item.Owner == 0 && !item.Used {
			cell := cellIndex(item.At)
			idx.loot[cell] = append(idx.loot[cell], item.ID)
		}
	}
	return idx
}

func (idx *AreaIndex) around(at Vec) (players, loot []ID) {
	x, z := Cell(at)
	span := (Vision + ChunkSize - 1) / ChunkSize
	for j := max(z-span, 0); j <= min(z+span, Chunks-1); j++ {
		for i := max(x-span, 0); i <= min(x+span, Chunks-1); i++ {
			cell := j*Chunks + i
			players = append(players, idx.players[cell]...)
			loot = append(loot, idx.loot[cell]...)
		}
	}
	slices.Sort(players)
	slices.Sort(loot)
	return players, loot
}

func contact(p *Player) Contact {
	return Contact{p.ID, p.Name, p.Team, p.At, p.Y, p.Yaw, p.Status, p.Bot}
}

func (m *Match) viewpoint(p *Player, follow ID) *Player {
	if p.Status != Out {
		return p
	}
	valid := func(q *Player) bool {
		return q != nil && q.Team == p.Team && q.Status != Out && q.Connected
	}
	if q := m.Player(follow); valid(q) {
		return q
	}
	for i := range m.Players {
		if q := &m.Players[i]; valid(q) {
			return q
		}
	}
	return nil
}

func (m *Match) View(id, follow ID, idx *AreaIndex, seal Seal) Snapshot {
	p := m.Player(id)
	if p == nil {
		return Snapshot{}
	}
	s := Snapshot{Tick: m.Tick, Self: *p, Storm: m.Storm.At(m.Tick), Result: m.Result, Seal: seal,
		Nearby: []Contact{}, Loot: []Item{}, Pack: []Item{}, Events: []Event{}}
	s.Self.Inventory = append([]ID{}, p.Inventory...)
	teams := map[int]bool{}
	for _, q := range m.Players {
		if q.Status != Out {
			s.Alive++
			teams[q.Team] = true
		}
	}
	s.Teams = len(teams)
	for _, item := range p.Inventory {
		s.Pack = append(s.Pack, *m.item(item))
	}
	if ping, ok := m.Pings[p.Team]; ok && ping.Expires > m.Tick {
		s.Ping = &ping
	}
	f := m.viewpoint(p, follow)
	if f == nil {
		return s
	}
	focus := contact(f)
	s.Focus = &focus
	if idx == nil {
		idx = m.Index()
	}
	candidates, loot := idx.around(f.At)
	visible := map[ID]bool{f.ID: true}
	for _, id := range candidates {
		q := m.Player(id)
		if q.ID == f.ID || q.At.Sub(f.At).Len() > Vision {
			continue
		}
		if q.Team != p.Team && !m.World.Visible(f.At, f.Y+1.6, q.At, q.Y+1) {
			continue
		}
		if len(s.Nearby) >= entityBudget {
			break
		}
		s.Nearby = append(s.Nearby, contact(q))
		visible[q.ID] = true
	}
	for _, id := range loot {
		item := m.item(id)
		if len(s.Loot) >= 40 {
			break
		}
		if item.At.Sub(f.At).Len() > 39 || !m.World.Visible(f.At, f.Y+1.6, item.At, m.World.Height(item.At)+0.7) {
			continue
		}
		s.Loot = append(s.Loot, *item)
	}
	at := len(m.Events)
	for at > 0 && m.Events[at-1].Tick >= m.Tick-10 && len(m.Events)-at < 160 {
		at--
	}
	for _, e := range m.Events[at:] {
		if e.Kind == "ping" {
			continue
		}
		if e.Actor != p.ID && e.Target != p.ID &&
			(!visible[e.Actor] || (e.Target != 0 && !visible[e.Target])) {
			continue
		}
		s.Events = append(s.Events, e)
		if len(s.Events) == 15 {
			break
		}
	}
	return s
}
