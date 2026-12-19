package game

import (
	"errors"
	"math"
	"slices"
)

const (
	carryMax    = 4
	reviveTicks = 26
	reviveRange = 3.8
	pickRange   = 4.1
	graceTicks  = 16 * TickRate
	bleedTicks  = 18 * TickRate
)

type Ping struct {
	At      Vec `json:"at"`
	By      ID  `json:"by"`
	Expires int `json:"expires"`
}

type Match struct {
	Config    Config
	World     *World
	Players   []Player
	Items     []Item
	Storm     Storm
	StormSeed uint64
	Tick      int
	Result    *Result
	Events    []Event
	Frames    []Frame
	Pings     map[int]Ping
	revives   map[ID]reviveState
}

type reviveState struct {
	by    ID
	count int
}
type hit struct {
	actor, target ID
	amount        int
	kind          string
}

func NewMatch(c Config, roster []Member, stormSeed uint64, world *World) (*Match, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if len(roster) != c.Size {
		return nil, errors.New("roster size mismatch")
	}
	if world == nil {
		world = NewWorld(c.MapSeed)
	}
	if world.Seed != c.MapSeed {
		return nil, errors.New("map revision mismatch")
	}
	m := &Match{Config: c, World: world, StormSeed: stormSeed, Storm: Schedule(c, stormSeed), Items: world.Items(),
		Pings: make(map[int]Ping), revives: make(map[ID]reviveState)}
	for i, r := range roster {
		if r.ID != ID(i+1) || r.Team != i/c.Group+1 || len(r.Name) == 0 || len(r.Name) > 64 {
			return nil, errors.New("invalid roster member")
		}
		at := m.carrierAt(0).Add(m.carrierOffset(r.ID))
		m.Players = append(m.Players, Player{Member: r, At: at, Y: 82, Status: Carrier, Energy: 100, Connected: true, Inventory: []ID{}})
	}
	return m, nil
}

func (m *Match) Player(id ID) *Player {
	if id > 0 && int(id) <= len(m.Players) {
		return &m.Players[id-1]
	}
	return nil
}
func (m *Match) item(id ID) *Item {
	if id > 0 && int(id) <= len(m.Items) {
		return &m.Items[id-1]
	}
	return nil
}
func (m *Match) log(kind string, actor, target, item ID, n int, at Vec) {
	m.Events = append(m.Events, Event{m.Tick, kind, actor, target, item, n, at})
}
func (m *Match) carrierAt(tick int) Vec {
	f := bound(float64(tick)/float64(FlightEnd(m.Config)), 0, 1)
	return Vec{48 + float64(416*f), 74 + float64(324*f)}
}
func (m *Match) carrierOffset(id ID) Vec {
	return Vec{float64((id%5)-2) * 0.9, float64((id%7)-3) * 0.7}
}

// Step owns the complete order for one authoritative tick. Supplied input can
// contain duplicate packets, but a player has at most one accepted intent in a tick.
func (m *Match) Step(input Frame, record bool) {
	if m.Result != nil {
		return
	}
	m.Tick++
	f := Frame{Tick: m.Tick}
	seen := make(map[ID]bool, len(input.Presence))
	for _, e := range input.Presence {
		p := m.Player(e.Player)
		if p == nil || p.Bot || seen[e.Player] || p.Connected == e.Online {
			continue
		}
		seen[e.Player] = true
		p.Connected = e.Online
		p.last = Command{}
		p.OfflineAt = m.Tick
		kind := "disconnect"
		if e.Online {
			kind = "reconnect"
		}
		m.log(kind, p.ID, 0, 0, 0, p.At)
		f.Presence = append(f.Presence, e)
	}
	var chosen [65]Command
	for _, c := range input.Commands {
		p := m.Player(c.Player)
		if p == nil || !p.Connected || p.Status == Out || c.Seq <= p.Seq || c.Validate() != nil {
			continue
		}
		if c.Seq > chosen[p.ID].Seq {
			chosen[p.ID] = c
		}
	}
	for i := range m.Players {
		p := &m.Players[i]
		c := chosen[p.ID]
		if c.Seq > 0 {
			p.Seq = c.Seq
			p.last = Command{X: c.X, Z: c.Z, Yaw: c.Yaw}
			p.lastAt = m.Tick
			f.Commands = append(f.Commands, c)
		} else if p.Connected && m.Tick-p.lastAt <= 5 {
			c = p.last
		}
		chosen[p.ID] = c
		m.advance(p, c)
	}
	view := m.Storm.At(m.Tick)
	hits := m.actions(chosen, view)
	m.resolveHits(hits)
	m.endTick()
	if record {
		m.Frames = append(m.Frames, f)
	}
}

func (m *Match) advance(p *Player, c Command) {
	switch p.Status {
	case Carrier:
		p.At = m.carrierAt(m.Tick).Add(m.carrierOffset(p.ID))
		p.Y = 82
		if c.Jump || m.Tick >= FlightEnd(m.Config) {
			p.Status = Gliding
			m.log("drop", p.ID, 0, 0, 0, p.At)
		}
	case Gliding:
		move := Vec{c.X, c.Z}
		if move.Len() > 1 {
			move = move.Unit()
		}
		p.At = p.At.Add(move.Mul(1.4))
		p.At = Vec{quantize(bound(p.At.X, 1, MapSize-1)), quantize(bound(p.At.Z, 1, MapSize-1))}
		p.Y = quantize(p.Y - 1.02)
		if p.Y <= m.World.Height(p.At)+0.4 {
			p.Status = Active
			p.Y = m.World.Height(p.At)
			m.log("land", p.ID, 0, 0, 0, p.At)
		}
	case Active, Down:
		speed := 0.54
		if p.Status == Down {
			speed = 0.19
		}
		if m.World.Height(p.At) < 0 {
			speed *= 0.61
		}
		move := Vec{c.X, c.Z}
		if move.Len() > 1 {
			move = move.Unit()
		}
		p.At = m.World.Walk(p.At, move.Mul(speed))
		p.Y = m.World.Height(p.At)
	}
	if c.Player != 0 || c.X != 0 || c.Z != 0 {
		p.Yaw = c.Yaw
	}
	if p.Status == Active || p.Status == Down {
		p.Visited |= 1 << BiomeAt(p.At)
	}
}

func (m *Match) actions(commands [65]Command, storm StormView) []hit {
	hits := make([]hit, 0, len(m.Players))
	attempts := make(map[ID]bool)
	for i := range m.Players {
		p := &m.Players[i]
		c := commands[p.ID]
		if p.Status == Out {
			continue
		}
		if (p.Status == Active || p.Status == Down) && p.At.Sub(storm.Center).Len() > storm.Radius {
			p.Outside++
			if m.Tick%TickRate == 0 {
				hits = append(hits, hit{0, p.ID, 3 + storm.Phase*2, "storm"})
			}
		}
		if !p.Connected && !p.Bot && m.Tick-p.OfflineAt >= graceTicks {
			hits = append(hits, hit{0, p.ID, 200, "timeout"})
			continue
		}
		if p.Status != Active || !p.Connected {
			continue
		}
		m.transfer(p, c)
		if c.Ping {
			// One marker per team. Repeated requests cannot cause unbounded state.
			m.Pings[p.Team] = Ping{p.At, p.ID, m.Tick + 6*TickRate}
			m.log("ping", p.ID, 0, 0, 0, p.At)
		}
		if c.Revive > 0 && !attempts[c.Revive] && m.revive(p, c.Revive) {
			attempts[c.Revive] = true
		}
		if c.Pulse && m.Tick >= p.NextPulse {
			if h, ok := m.pulse(p); ok {
				hits = append(hits, h)
			}
		}
	}
	for id := range m.revives {
		if !attempts[id] {
			delete(m.revives, id)
		}
	}
	return hits
}

func (m *Match) transfer(p *Player, c Command) {
	if item := m.item(c.Release); item != nil && item.Owner == p.ID {
		m.release(p, item)
	}
	if item := m.item(c.Pick); item != nil && !item.Used && item.Owner == 0 && len(p.Inventory) < carryMax && item.At.Sub(p.At).Len() <= pickRange &&
		m.World.Visible(p.At, p.Y+1, item.At, m.World.Height(item.At)+0.65) {
		item.Owner = p.ID
		item.Cached = false
		p.Inventory = append(p.Inventory, item.ID)
		p.Looted++
		if p.Equipped == 0 && (item.Kind == Burst || item.Kind == Arc) {
			p.Equipped = item.ID
		}
		m.log("pickup", p.ID, 0, item.ID, 0, item.At)
	}
	if item := m.item(c.Equip); item != nil && item.Owner == p.ID && (item.Kind == Burst || item.Kind == Arc) {
		p.Equipped = item.ID
	}
	if item := m.item(c.Use); item != nil && item.Owner == p.ID {
		m.use(p, item)
	}
}

func (m *Match) release(p *Player, item *Item) {
	item.Owner, item.At = 0, p.At
	p.Inventory = slices.DeleteFunc(p.Inventory, func(id ID) bool { return id == item.ID })
	if p.Equipped == item.ID {
		p.Equipped = 0
	}
	m.log("release", p.ID, 0, item.ID, 0, p.At)
}

func (m *Match) use(p *Player, item *Item) {
	switch item.Kind {
	case Mend:
		if p.Energy == 100 {
			return
		}
		p.Energy = min(100, p.Energy+35)
	case Guard:
		if p.Shield >= 45 {
			return
		}
		p.Shield = min(50, p.Shield+30)
	case Skip:
		for n := 0; n < 13; n++ {
			p.At = m.World.Walk(p.At, direction(p.Yaw).Mul(0.55))
		}
		p.Y = m.World.Height(p.At)
	default:
		return
	}
	item.Used = true
	item.Owner = 0
	p.Inventory = slices.DeleteFunc(p.Inventory, func(id ID) bool { return id == item.ID })
	m.log("use", p.ID, 0, item.ID, 0, p.At)
}

func (m *Match) revive(p *Player, id ID) bool {
	target := m.Player(id)
	if target == nil || target.Status != Down || target.Team != p.Team || !target.Connected ||
		target.At.Sub(p.At).Len() > reviveRange || !m.World.Visible(p.At, p.Y+1, target.At, target.Y+0.5) {
		return false
	}
	s := m.revives[id]
	if s.by != p.ID {
		s = reviveState{by: p.ID}
	}
	s.count++
	if s.count == reviveTicks {
		target.Status, target.Energy = Active, 36
		p.Revives++
		delete(m.revives, id)
		m.log("revive", p.ID, id, 0, 36, target.At)
		return true
	}
	m.revives[id] = s
	return true
}

func (m *Match) pulse(p *Player) (hit, bool) {
	damage, distance, spread, cool := 17, 32.0, 0.16, 13
	if item := m.item(p.Equipped); item != nil {
		switch item.Kind {
		case Burst:
			damage, distance, spread, cool = 26, 55, 0.115, 12
		case Arc:
			damage, distance, spread, cool = 39, 20, 0.36, 18
		}
		if item.Rarity == Refined {
			damage += 3
		}
		if item.Rarity == Radiant {
			damage += 6
		}
	}
	p.NextPulse = m.Tick + cool
	m.log("pulse", p.ID, 0, p.Equipped, 0, p.At)
	facing := direction(p.Yaw)
	var closest *Player
	nearest := distance
	for i := range m.Players {
		q := &m.Players[i]
		if q.Team == p.Team || (q.Status != Active && q.Status != Down) {
			continue
		}
		d := q.At.Sub(p.At)
		n := d.Len()
		if n > nearest {
			continue
		}
		dot := d.X*facing.X + d.Z*facing.Z
		if n > 1.1 && (dot < 0 || dot < n*math.Cos(spread)) {
			continue
		}
		if !m.World.Visible(p.At, p.Y+1.6, q.At, q.Y+0.95) {
			continue
		}
		nearest, closest = n, q
	}
	if closest == nil {
		return hit{}, false
	}
	return hit{p.ID, closest.ID, damage, "contact"}, true
}

func (m *Match) resolveHits(hits []hit) {
	for _, h := range hits {
		p := m.Player(h.target)
		if p.Status == Out {
			continue
		}
		if h.kind == "timeout" {
			m.eliminate(p, 0, "timeout")
			continue
		}
		n := h.amount
		if h.kind == "contact" && p.Shield > 0 {
			absorbed := min(n, p.Shield)
			p.Shield -= absorbed
			n -= absorbed
		}
		p.Energy = max(0, p.Energy-n)
		m.log(h.kind, h.actor, p.ID, 0, h.amount, p.At)
		if p.Energy > 0 {
			continue
		}
		if p.Status == Active && m.Config.Group > 1 && m.canRescue(p) {
			p.Status, p.Energy, p.DownAt = Down, 30, m.Tick
			m.log("knock", h.actor, p.ID, 0, 0, p.At)
			continue
		}
		m.eliminate(p, h.actor, h.kind)
	}
}

func (m *Match) canRescue(p *Player) bool {
	for i := range m.Players {
		q := &m.Players[i]
		if q.ID != p.ID && q.Team == p.Team && (q.Status == Active || q.Status == Carrier || q.Status == Gliding) {
			return true
		}
	}
	return false
}

func (m *Match) eliminate(p *Player, by ID, reason string) {
	p.Status, p.Energy = Out, 0
	for len(p.Inventory) > 0 {
		m.release(p, m.item(p.Inventory[0]))
	}
	if other := m.Player(by); other != nil {
		other.Tags++
	}
	m.log("out", by, p.ID, 0, 0, p.At)
	if reason == "timeout" {
		m.log("expire", 0, p.ID, 0, 0, p.At)
	}
}

func (m *Match) endTick() {
	teams := map[int]bool{}
	for i := range m.Players {
		p := &m.Players[i]
		if p.Status == Down && (!m.canRescue(p) || m.Tick-p.DownAt >= bleedTicks) {
			m.eliminate(p, 0, "bleed")
		}
		if p.Status != Out {
			teams[p.Team] = true
		}
	}
	if len(teams) > 1 && m.Tick < m.Storm.End {
		return
	}
	r := Result{Tick: m.Tick, Reason: "draw"}
	switch {
	case len(teams) == 1:
		for team := range teams {
			r.Team = team
		}
		r.Reason = "last-team"
	case len(teams) > 1:
		r.Reason = "overtime"
	}
	m.Result = &r
	m.log("result", 0, 0, 0, r.Team, Vec{})
}
