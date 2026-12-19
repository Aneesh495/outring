package game

import "math"

type botTargets struct {
	enemy *Player
	ally  *Player
	item  *Item
}
type Navigator struct {
	waypoints map[ID]Vec
	nextRoute map[ID]int
}

func NewNavigator() *Navigator {
	return &Navigator{waypoints: make(map[ID]Vec), nextRoute: make(map[ID]int)}
}

func (m *Match) BotInputs(nav *Navigator) []Command {
	idx := m.Index()
	res := make([]Command, 0, len(m.Players))
	for i := range m.Players {
		p := &m.Players[i]
		if !p.Bot || p.Status == Out {
			continue
		}
		res = append(res, nav.command(m, p, idx))
	}
	return res
}

func (n *Navigator) command(m *Match, p *Player, idx *AreaIndex) Command {
	c := Command{Player: p.ID, Seq: p.Seq + 1, Yaw: p.Yaw}
	key := Mix(uint64(p.Team)*97 + m.Config.MapSeed)
	stations := [4]Vec{{136, 151}, {319, 183}, {191, 314}, {374, 358}}
	anchor := stations[(p.Team-1)%len(stations)]
	anchor = anchor.Add(direction(fraction(key) * 2 * math.Pi).Mul(fraction(key+7) * 29))
	offset := float64((int(p.ID)-1)%m.Config.Group) * 2.2
	anchor = anchor.Add(Vec{offset, -offset})
	if p.Status == Carrier {
		from, to := m.carrierAt(0), m.carrierAt(FlightEnd(m.Config))
		lane, target := to.Sub(from), anchor.Sub(from)
		at := bound((lane.X*target.X+lane.Z*target.Z)/(lane.X*lane.X+lane.Z*lane.Z), 0.05, 0.95)
		c.Jump = m.Tick >= int(at*float64(FlightEnd(m.Config)))
		return c
	}
	storm := m.Storm.At(m.Tick)
	if p.Status == Gliding {
		d := anchor.Sub(p.At).Mul(1 / 1.4)
		if d.Len() > 1 {
			d = d.Unit()
		}
		c.X, c.Z, c.Yaw = d.X, d.Z, math.Atan2(d.X, -d.Z)
		return c
	}

	adaptive := m.Config.BotStyle == "adaptive" || (m.Config.BotStyle == "mixed" && p.Team%2 == 0)
	t := m.observe(p, idx, adaptive)
	dest := storm.Center
	if storm.Next != nil && adaptive {
		dest = storm.Next.Center
	}
	outer := p.At.Sub(storm.Center).Len() > storm.Radius-13
	if adaptive && storm.Next != nil && m.Tick > storm.Next.Shrink-80 {
		outer = outer || p.At.Sub(storm.Next.Center).Len() > storm.Next.Radius-8
	}
	if p.Status == Down {
		if t.ally != nil {
			dest = t.ally.At
		}
	} else {
		if t.ally != nil && t.ally.Status == Down && adaptive && !outer {
			dest = t.ally.At
			if dest.Sub(p.At).Len() < reviveRange-0.3 {
				c.Revive = t.ally.ID
			}
		} else if t.enemy != nil && !outer {
			dest = t.enemy.At
			if dest.Sub(p.At).Len() < 27 {
				dest = p.At
			}
		} else if t.item != nil && !outer {
			dest = t.item.At
			if dest.Sub(p.At).Len() < pickRange-0.3 {
				c.Pick = t.item.ID
			}
		}
		for _, id := range p.Inventory {
			item := m.item(id)
			if (item.Kind == Mend && p.Energy < 61) || (item.Kind == Guard && p.Shield <= 20) {
				c.Use = id
				break
			}
		}
		if t.enemy != nil && c.Revive == 0 {
			d := t.enemy.At.Sub(p.At)
			c.Pulse = d.Len() < 56
			c.Yaw = math.Atan2(d.X, -d.Z)
		}
	}
	if c.Revive != 0 || dest.Sub(p.At).Len() < 2 {
		return c
	}
	step := n.route(m, p, dest, adaptive)
	c.X, c.Z = step.X, step.Z
	if !c.Pulse {
		c.Yaw = math.Atan2(step.X, -step.Z)
	}
	return c
}

func (m *Match) observe(p *Player, idx *AreaIndex, adaptive bool) botTargets {
	var t botTargets
	contacts, loot := idx.around(p.At)
	nearEnemy, nearAlly, nearItem := 62.0, 34.0, 28.0
	for _, id := range contacts {
		if id == p.ID {
			continue
		}
		q := m.Player(id)
		if q.Status != Active && q.Status != Down {
			continue
		}
		n := q.At.Sub(p.At).Len()
		if q.Team == p.Team {
			if n < nearAlly && (p.Status == Down && q.Status == Active || p.Status == Active && q.Status == Down) {
				t.ally, nearAlly = q, n
			}
			continue
		}
		if n >= nearEnemy || p.Status == Down || !m.World.Visible(p.At, p.Y+1.55, q.At, q.Y+0.95) {
			continue
		}
		t.enemy, nearEnemy = q, n
	}
	if len(p.Inventory) >= carryMax || t.enemy != nil || p.Status == Down {
		return t
	}
	for _, id := range loot {
		item := m.item(id)
		d := item.At.Sub(p.At).Len()
		if adaptive {
			if p.Equipped == 0 && (item.Kind == Burst || item.Kind == Arc) {
				d *= 0.58
			}
			if item.Kind == Skip {
				d *= 1.7
			}
			if item.Rarity == Radiant {
				d *= 0.76
			}
		}
		if d < nearItem && m.World.Visible(p.At, p.Y+1.5, item.At, m.World.Height(item.At)+0.7) {
			t.item, nearItem = item, d
		}
	}
	return t
}

// Route chooses a neighboring cell waypoint for long journeys. At ground
// level it samples traversable headings without using any hidden player data.
func (n *Navigator) route(m *Match, p *Player, goal Vec, adaptive bool) Vec {
	d := goal.Sub(p.At)
	if adaptive && d.Len() > 46 {
		if old, ok := n.waypoints[p.ID]; !ok || p.At.Sub(old).Len() < 4 || n.nextRoute[p.ID] <= m.Tick {
			x, z := Cell(p.At)
			best := math.Inf(1)
			for dz := -1; dz <= 1; dz++ {
				for dx := -1; dx <= 1; dx++ {
					if dx == 0 && dz == 0 {
						continue
					}
					i, j := x+dx, z+dz
					if i < 0 || i >= Chunks || j < 0 || j >= Chunks {
						continue
					}
					here := Vec{float64(i*ChunkSize + ChunkSize/2), float64(j*ChunkSize + ChunkSize/2)}
					score := goal.Sub(here).Len() + math.Abs(m.World.Height(here)-p.Y)*1.8
					if m.World.Height(here) < 0 {
						score += 19
					}
					if score < best {
						best, n.waypoints[p.ID] = score, here
					}
				}
			}
			n.nextRoute[p.ID] = m.Tick + 29
		}
		d = n.waypoints[p.ID].Sub(p.At)
	}
	heading := math.Atan2(d.X, -d.Z)
	for _, rot := range []float64{0, 0.48, -0.48, 1.05, -1.05, 1.65, -1.65, 2.5} {
		step := direction(heading + rot)
		next := m.World.Walk(p.At, step.Mul(0.54))
		if next.Sub(p.At).Len() > 0.23 {
			return step
		}
	}
	return Vec{}
}
