package evidence

import (
	"errors"
	"fmt"
	"math"

	"github.com/Aneesh495/outring/internal/game"
)

type Finale struct {
	Tick             int     `json:"contentionTick"`
	Item             game.ID `json:"item"`
	Owner            game.ID `json:"owner"`
	Revived          game.ID `json:"revived"`
	Disconnected     game.ID `json:"disconnected"`
	Winner           int     `json:"winner"`
	End              int     `json:"endTick"`
	Radius           float64 `json:"radius"`
	SpectatorChecked bool    `json:"spectatorChecked"`
}

// RunFinale pilots four clients using recorded inputs from the carrier onward.
// Its storm seed is fixed before play, just like a private league fixture.
func RunFinale(source string) (Envelope, Finale, error) {
	cfg := game.Config{Version: 1, Group: 2, Size: 4, Preset: game.Rapid, MapSeed: 172403, BotStyle: "direct"}
	world := game.NewWorld(cfg.MapSeed)
	for seed := uint64(1); seed <= 320; seed++ {
		s := game.Schedule(cfg, seed)
		zone := s.Phases[5]
		for _, item := range world.Items() {
			if item.At.Sub(zone.Center).Len() > 3 || math.Abs(item.At.X-item.At.Z) > 57 {
				continue
			}
			e, r, err := pilotFinale(cfg, world, seed, item, source)
			if err == nil {
				return e, r, nil
			}
		}
	}
	return Envelope{}, Finale{}, errors.New("no finale fixture completed all four simultaneous outcomes")
}

func pilotFinale(cfg game.Config, w *game.World, seed uint64, item game.Item, source string) (Envelope, Finale, error) {
	roster := game.Roster(cfg, []string{"Tern", "Lark", "Nook", "Flint"})
	m, err := game.NewMatch(cfg, roster, seed, w)
	if err != nil {
		return Envelope{}, Finale{}, err
	}
	s := m.Storm
	seal := game.SignStorm(cfg, seed, FixtureKey("finale"))
	result := Finale{Item: item.ID}
	targets := [4]game.Vec{
		item.At.Add(game.Vec{X: -1.6, Z: -1.4}), item.At.Add(game.Vec{Z: 1.4}),
		item.At.Add(game.Vec{X: 2.7, Z: 1.4}), item.At.Add(game.Vec{X: 1.4, Z: -2.5}),
	}
	witnesses := []Witness{{Player: 1, View: m.View(1, 0, nil, seal)}}
	startRevive, duelTick := 0, 0
	for m.Result == nil {
		now := m.Tick + 1
		if m.Player(2).Status == game.Down && startRevive == 0 {
			startRevive = now
			duelTick = now + 25
		}
		frame := game.Frame{}
		if duelTick != 0 && now == duelTick {
			frame.Presence = []game.Presence{{Player: 4, Online: false}}
		}
		if result.Tick != 0 && now == result.Tick+9 {
			frame.Presence = []game.Presence{{Player: 4, Online: true}}
		}
		for i, p := range m.Players {
			if p.Status == game.Out || (!p.Connected && now != result.Tick+9) {
				continue
			}
			cmd := game.Command{Player: p.ID, Seq: p.Seq + 1, Yaw: p.Yaw}
			goal := targets[i]
			if p.Status == game.Carrier {
				d := p.At.Sub(item.At).Len()
				cmd.Jump = d < 47 || now >= 68
			} else if p.Status == game.Gliding {
				move := goal.Sub(p.At).Mul(1 / 1.4)
				if move.Len() > 1 {
					move = move.Unit()
				}
				cmd.X, cmd.Z = move.X, move.Z
			} else {
				move := fixtureMove(w, p.At, goal)
				cmd.X, cmd.Z = move.X, move.Z
			}
			if p.ID == 3 && now >= s.Phases[4].Announce && startRevive == 0 && p.Status == game.Active {
				d := m.Player(2).At.Sub(p.At)
				cmd.Yaw, cmd.Pulse = math.Atan2(d.X, -d.Z), d.Len() < 8
			}
			if startRevive != 0 && now <= duelTick && p.ID == 1 {
				cmd.Revive = 2
			}
			if duelTick != 0 && now == duelTick && (p.ID == 1 || p.ID == 3) {
				cmd.Pick = item.ID
			}
			// Once the shared tick has been observed, remaining clients pursue
			// and pulse the closest standing rival to finish the match.
			if result.Tick != 0 && now > result.Tick+12 && p.Status == game.Active {
				var enemy *game.Player
				distance := math.Inf(1)
				for _, q := range m.Players {
					d := q.At.Sub(p.At).Len()
					if q.Team != p.Team && (q.Status == game.Active || q.Status == game.Down) && d < distance {
						enemy = m.Player(q.ID)
						distance = d
					}
				}
				if enemy != nil {
					d := enemy.At.Sub(p.At)
					cmd.Yaw, cmd.Pulse = math.Atan2(d.X, -d.Z), true
					if distance > 5 {
						move := fixtureMove(w, p.At, enemy.At)
						cmd.X, cmd.Z = move.X, move.Z
					}
				}
			}
			frame.Commands = append(frame.Commands, cmd)
		}
		offset := len(m.Events)
		m.Step(frame, true)
		if duelTick != 0 && m.Tick == duelTick {
			result.Tick = m.Tick
			result.Owner = m.Items[item.ID-1].Owner
			result.Radius = m.Storm.At(m.Tick).Radius
			for _, event := range m.Events[offset:] {
				if event.Kind == "revive" && event.Actor == 1 && event.Target == 2 {
					result.Revived = 2
				}
				if event.Kind == "disconnect" && event.Actor == 4 {
					result.Disconnected = 4
				}
			}
			if result.Owner != 1 || result.Revived != 2 || result.Disconnected != 4 || result.Radius > 31 {
				return Envelope{}, result, fmt.Errorf("finale inputs did not converge at %d", m.Tick)
			}
			witnesses = append(witnesses, Witness{Player: 1, Follow: 3, View: m.View(1, 3, nil, seal)})
		}
		for _, p := range m.Players {
			if result.Tick != 0 && !result.SpectatorChecked && p.Status == game.Out {
				follow := m.Players[(int(p.ID)+1)%4].ID
				if m.Player(follow).Team == p.Team {
					follow = m.Players[(int(p.ID)+2)%4].ID
				}
				v := m.View(p.ID, follow, nil, seal)
				if v.Focus != nil && v.Focus.Team != p.Team {
					return Envelope{}, result, errors.New("rival spectator reveal")
				}
				witnesses = append(witnesses, Witness{Player: p.ID, Follow: follow, View: v})
				result.SpectatorChecked = true
			}
		}
	}
	if result.Tick == 0 || !result.SpectatorChecked {
		return Envelope{}, result, errors.New("incomplete dense finale")
	}
	result.Winner, result.End = m.Result.Team, m.Result.Tick
	witnesses = append(witnesses, Witness{Player: 1, Follow: 3, View: m.View(1, 3, nil, seal)})
	e := Capture(m, seal, source, witnesses)
	return e, result, Verify(e, source, seal.PublicKey)
}

func fixtureMove(w *game.World, from, to game.Vec) game.Vec {
	d := to.Sub(from)
	if d.Len() < .06 {
		return game.Vec{}
	}
	if d.Len() < .54 {
		return d.Mul(1 / .54)
	}
	yaw := math.Atan2(d.X, -d.Z)
	var best game.Vec
	score := math.Inf(1)
	for _, offset := range []float64{0, .44, -.44, .83, -.83, 1.13, -1.13, 1.50, -1.50} {
		s := game.Vec{X: math.Sin(yaw + offset), Z: -math.Cos(yaw + offset)}
		p := w.Walk(from, s.Mul(.54))
		if p.Sub(from).Len() < .09 {
			continue
		}
		n := p.Sub(to).Len() + math.Abs(offset)*.085
		if n < score {
			best, score = s, n
		}
	}
	return best
}
