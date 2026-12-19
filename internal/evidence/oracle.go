package evidence

import (
	"errors"
	"fmt"

	"github.com/Aneesh495/outring/internal/game"
)

type ledgerPlayer struct {
	team                  int
	status                game.Status
	online                bool
	tags, revives, looted int
}

// verifyLedger consumes events without executing movement, simulation ticks,
// targeting, bots, input resolution or the production winner procedure.
func verifyLedger(r Replay) error {
	if err := r.Config.Validate(); err != nil {
		return err
	}
	if len(r.Roster) != r.Config.Size || len(r.Final) != r.Config.Size {
		return errors.New("ledger roster mismatch")
	}
	players := map[game.ID]*ledgerPlayer{}
	for i, p := range r.Roster {
		if p.ID != game.ID(i+1) || p.Team != i/r.Config.Group+1 {
			return errors.New("ledger invalid team")
		}
		players[p.ID] = &ledgerPlayer{team: p.Team, status: game.Carrier, online: true}
	}
	owners := map[game.ID]game.ID{}
	used := map[game.ID]bool{}
	terminal := 0
	last := 0
	for _, e := range r.Events {
		failure := func(reason string) error { return fmt.Errorf("ledger tick %d %s: %s", e.Tick, e.Kind, reason) }
		if e.Tick < last || e.Tick < 1 || e.Tick > r.Result.Tick || terminal != 0 {
			return failure("invalid event order")
		}
		last = e.Tick
		p, q := players[e.Actor], players[e.Target]
		switch e.Kind {
		case "disconnect", "reconnect":
			online := e.Kind == "reconnect"
			if p == nil || p.online == online || r.Roster[e.Actor-1].Bot {
				return failure("invalid presence transition")
			}
			p.online = online
		case "drop":
			if p == nil || p.status != game.Carrier {
				return failure("invalid deployment")
			}
			p.status = game.Gliding
		case "land":
			if p == nil || p.status != game.Gliding {
				return failure("invalid landing")
			}
			p.status = game.Active
		case "pickup":
			if p == nil || p.status != game.Active || !p.online || e.Item == 0 || owners[e.Item] != 0 || used[e.Item] {
				return failure("duplicate or impossible transfer")
			}
			owners[e.Item] = e.Actor
			p.looted++
		case "release", "use":
			if p == nil || e.Item == 0 || owners[e.Item] != e.Actor || used[e.Item] {
				return failure("inventory owner mismatch")
			}
			if e.Kind == "use" {
				used[e.Item] = true
			}
			delete(owners, e.Item)
		case "knock":
			if q == nil || q.status != game.Active || r.Config.Group == 1 {
				return failure("invalid knock")
			}
			q.status = game.Down
		case "revive":
			if p == nil || q == nil || p.team != q.team || p.status != game.Active || q.status != game.Down || !p.online || !q.online || e.Amount != 36 {
				return failure("invalid revive")
			}
			q.status = game.Active
			p.revives++
		case "out":
			if q == nil || q.status == game.Out {
				return failure("invalid elimination")
			}
			if p != nil {
				if p.team == q.team {
					return failure("invalid scoring team")
				}
				p.tags++
			}
			q.status = game.Out
		case "result":
			if e.Amount != r.Result.Team || e.Tick != r.Result.Tick {
				return failure("winner receipt mismatch")
			}
			terminal = e.Tick
		case "pulse", "ping", "contact", "storm", "expire":
		default:
			return failure("unknown event kind")
		}
	}
	if terminal == 0 {
		return errors.New("ledger lacks winner receipt")
	}
	survivors := map[int]bool{}
	bag := map[game.ID]game.ID{}
	for i, p := range r.Final {
		q := players[p.ID]
		if q == nil || p.ID != game.ID(i+1) || q.status != p.Status || q.online != p.Connected || q.tags != p.Tags ||
			q.revives != p.Revives || q.looted != p.Looted || p.Team != q.team || len(p.Inventory) > 4 {
			return errors.New("ledger player totals disagree with recorded state")
		}
		if p.Status != game.Out {
			survivors[p.Team] = true
		}
		for _, id := range p.Inventory {
			if p.Status == game.Out || bag[id] != 0 || owners[id] != p.ID {
				return errors.New("ledger final inventory differs")
			}
			bag[id] = p.ID
		}
	}
	if len(bag) != len(owners) {
		return errors.New("ledger omitted inventory items")
	}
	switch r.Result.Reason {
	case "last-team":
		if len(survivors) != 1 || !survivors[r.Result.Team] {
			return errors.New("ledger winner is not sole surviving team")
		}
	case "draw":
		if len(survivors) != 0 || r.Result.Team != 0 {
			return errors.New("ledger draw contains surviving teams")
		}
	case "overtime":
		if len(survivors) < 2 || r.Result.Team != 0 || r.Result.Tick != game.Schedule(r.Config, r.StormSeed).End {
			return errors.New("ledger overtime mismatch")
		}
	default:
		return errors.New("ledger invalid terminal reason")
	}
	return nil
}
