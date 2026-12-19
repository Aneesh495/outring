package evidence

import (
	"errors"
	"fmt"

	"github.com/Aneesh495/outring/internal/game"
)

type Contention struct {
	Rounds           int `json:"rounds"`
	Transitions      int `json:"verifiedTransitions"`
	ContestedPickups int `json:"contestedPickups"`
	Reconnects       int `json:"reconnects"`
	Duplicates       int `json:"duplicates"`
}

// RunContention isolates inventory and presence from the timed storm. Player
// locations are fixed on an existing cache and both players use normal frames.
func RunContention(rounds int) (Contention, error) {
	r := Contention{Rounds: rounds}
	if rounds < 1 || rounds > 50000 {
		return r, errors.New("contention rounds must be between 1 and 50000")
	}
	cfg := game.Config{Version: game.Protocol, Group: 1, Size: 2, Preset: game.Rapid, MapSeed: 172403, BotStyle: "direct"}
	m, err := game.NewMatch(cfg, game.Roster(cfg, []string{"Tern", "Lark"}), 354, nil)
	if err != nil {
		return r, err
	}
	m.Storm = game.Storm{Initial: game.Circle{Center: game.Vec{X: 256, Z: 256}, Radius: 730}, End: rounds*4 + 20}
	item := m.Items[len(m.Items)/2]
	for i := range m.Players {
		p := &m.Players[i]
		p.At, p.Y, p.Status = item.At, m.World.Height(item.At), game.Active
	}
	next := func(id game.ID) game.Command { return game.Command{Player: id, Seq: m.Player(id).Seq + 1} }
	expect := func(owner game.ID, online bool) error {
		if m.Result != nil || m.Player(1).Connected != online || m.Items[item.ID-1].Owner != owner {
			return fmt.Errorf("transition model disagreement at tick %d", m.Tick)
		}
		seen := 0
		for _, p := range m.Players {
			for _, i := range p.Inventory {
				if i != item.ID || p.ID != owner {
					return fmt.Errorf("incorrect inventory at tick %d", m.Tick)
				}
				seen++
			}
		}
		if (owner == 0 && seen != 0) || (owner != 0 && seen != 1) {
			r.Duplicates++
			return fmt.Errorf("duplicate or missing cache at tick %d", m.Tick)
		}
		r.Transitions++
		return nil
	}
	for i := 0; i < rounds; i++ {
		p, q := next(1), next(2)
		p.Pick, q.Pick = item.ID, item.ID
		m.Step(game.Frame{Commands: []game.Command{q, p, p}}, false)
		if err = expect(1, true); err != nil {
			return r, err
		}
		r.ContestedPickups++
		p, q = next(1), next(2)
		p.Release, q.Pick = item.ID, item.ID
		m.Step(game.Frame{Commands: []game.Command{q, p}}, false)
		if err = expect(2, true); err != nil {
			return r, err
		}
		p, q = next(1), next(2)
		p.Pick, q.Release = item.ID, item.ID
		m.Step(game.Frame{Presence: []game.Presence{{Player: 1, Online: false}}, Commands: []game.Command{p, q}}, false)
		if err = expect(0, false); err != nil {
			return r, err
		}
		m.Step(game.Frame{Presence: []game.Presence{{Player: 1, Online: true}}, Commands: []game.Command{{Player: 2, Seq: q.Seq, Pick: item.ID}}}, false)
		if err = expect(0, true); err != nil {
			return r, err
		}
		r.Reconnects++
	}
	return r, nil
}
