package evidence

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/Aneesh495/outring/internal/game"
)

type MatchMetrics struct {
	Group            int     `json:"group"`
	Population       int     `json:"population"`
	Ticks            int     `json:"ticks"`
	Winner           int     `json:"winner"`
	Reason           string  `json:"reason"`
	Pickups          int     `json:"pickups"`
	Knocks           int     `json:"knocks"`
	Revives          int     `json:"revives"`
	Reconnects       int     `json:"reconnects"`
	BiomeStarts      [4]int  `json:"biomeStarts"`
	BiomeExposure    [4]int  `json:"biomeExposurePlayerTicks"`
	BiomePickups     [4]int  `json:"biomePickups"`
	TickP95US        float64 `json:"tickP95Us"`
	PartitionP95US   float64 `json:"partitionP95Us"`
	BroadcastP95US   float64 `json:"broadcastP95Us"`
	SampledTicks     int     `json:"sampledTicks"`
	PartitionBytes   int     `json:"partitionBytes"`
	BroadcastBytes   int     `json:"broadcastBytes"`
	OverBudgetTicks  int     `json:"overBudgetTicks"`
	FinalCirclePeak  int     `json:"finalCirclePeak"`
	FinalCircleTick  int     `json:"finalCirclePeakTick"`
	SnapshotDelayP95 float64 `json:"stalePositionP95WorldUnits"`
	SnapshotDelayP99 float64 `json:"stalePositionP99WorldUnits"`
}

type BotTrial struct {
	Group    int          `json:"group"`
	Seed     uint64       `json:"seed"`
	Adaptive MatchMetrics `json:"adaptive"`
	Direct   MatchMetrics `json:"direct"`
}

type Campaign struct {
	Version    int               `json:"version"`
	Source     string            `json:"source"`
	Platform   string            `json:"platform"`
	Go         string            `json:"go"`
	Matches    []MatchMetrics    `json:"matches"`
	Load       MatchMetrics      `json:"load"`
	Trials     []BotTrial        `json:"botTrials"`
	Balance    BalanceTotals     `json:"counterbalancedBotResults"`
	Contention Contention        `json:"contention"`
	Finale     Finale            `json:"finale"`
	Negative   map[string]string `json:"semanticNegativeControls"`
}

func FixtureKey(label string) ed25519.PrivateKey {
	b := sha256.Sum256([]byte("outring-public-fixture-only:" + label))
	return ed25519.NewKeyFromSeed(b[:])
}

func Demo(cfg game.Config, seed uint64, source string, benchmark bool) (Envelope, MatchMetrics, error) {
	// Roster divides by cfg.Group, so reject an invalid configuration before building it.
	if err := cfg.Validate(); err != nil {
		return Envelope{}, MatchMetrics{}, err
	}
	m, err := game.NewMatch(cfg, game.Roster(cfg, nil), seed, nil)
	if err != nil {
		return Envelope{}, MatchMetrics{}, err
	}
	nav := game.NewNavigator()
	seal := game.SignStorm(cfg, seed, FixtureKey("demo"))
	stats := MatchMetrics{Group: cfg.Group, Population: cfg.Size}
	witnesses := []Witness{{Player: 1, View: m.View(1, 0, nil, seal)}}
	tickTimes := make([]float64, 0, m.Storm.End)
	var delayed [4][65]game.Vec
	var shifts, partitionTimes, broadcastTimes []float64
	for m.Result == nil {
		start := time.Now()
		var commands []game.Command
		if benchmark && m.Tick < m.Storm.Phases[4].Announce+32 {
			commands = denseInputs(m)
		} else {
			commands = m.BotInputs(nav)
		}
		f := game.Frame{Commands: commands}
		m.Step(f, true)
		tick := float64(time.Since(start).Nanoseconds()) / 1000
		tickTimes = append(tickTimes, tick)
		if tick > 50000 {
			stats.OverBudgetTicks++
		}
		if m.Tick%160 == 0 {
			witnesses = append(witnesses, Witness{Player: 1, View: m.View(1, 0, nil, seal)})
		}
		storm := m.Storm.At(m.Tick)
		inCircle := 0
		for _, p := range m.Players {
			if p.Status != game.Active && p.Status != game.Down {
				continue
			}
			if p.At.Sub(storm.Center).Len() > storm.Radius {
				stats.BiomeExposure[game.BiomeAt(p.At)]++
			}
			if storm.Radius <= 31 && p.At.Sub(storm.Center).Len() <= storm.Radius {
				inCircle++
			}
			if benchmark && m.Tick > 4 && delayed[m.Tick%4][p.ID] != (game.Vec{}) {
				shifts = append(shifts, p.At.Sub(delayed[m.Tick%4][p.ID]).Len())
			}
			delayed[m.Tick%4][p.ID] = p.At
		}
		if inCircle > stats.FinalCirclePeak {
			stats.FinalCirclePeak, stats.FinalCircleTick = inCircle, m.Tick
		}
		if benchmark && m.Tick%10 == 0 {
			index := m.Index()
			full := []game.Contact{}
			loot := []game.Item{}
			for _, p := range m.Players {
				if p.Status != game.Out {
					full = append(full, game.Contact{ID: p.ID, Name: p.Name, Team: p.Team, At: p.At, Y: p.Y, Yaw: p.Yaw, Status: p.Status, Bot: p.Bot})
				}
			}
			for _, it := range m.Items {
				if it.Owner == 0 && !it.Used {
					loot = append(loot, it)
				}
			}
			stats.SampledTicks++
			views := make([]game.Snapshot, 0, len(m.Players))
			t0 := time.Now()
			for _, p := range m.Players {
				v := m.View(p.ID, 0, index, seal)
				views = append(views, v)
				data, _ := json.Marshal(v)
				stats.PartitionBytes += len(data)
			}
			partitionTimes = append(partitionTimes, float64(time.Since(t0).Nanoseconds())/1000)
			t0 = time.Now()
			for _, v := range views {
				v.Nearby, v.Loot = full, loot
				data, _ := json.Marshal(v)
				stats.BroadcastBytes += len(data)
			}
			broadcastTimes = append(broadcastTimes, float64(time.Since(t0).Nanoseconds())/1000)
		}
	}
	witnesses = append(witnesses, Witness{Player: 1, View: m.View(1, 0, nil, seal)})
	stats.Ticks, stats.Winner, stats.Reason = m.Result.Tick, m.Result.Team, m.Result.Reason
	stats.TickP95US = percentile95(tickTimes)
	stats.PartitionP95US = percentile95(partitionTimes)
	stats.BroadcastP95US = percentile95(broadcastTimes)
	stats.SnapshotDelayP95 = percentile95(shifts)
	if len(shifts) > 0 {
		stats.SnapshotDelayP99 = shifts[(len(shifts)*99-1)/100]
	}
	for _, e := range m.Events {
		switch e.Kind {
		case "land":
			stats.BiomeStarts[game.BiomeAt(e.At)]++
		case "pickup":
			stats.Pickups++
			stats.BiomePickups[game.BiomeAt(e.At)]++
		case "knock":
			stats.Knocks++
		case "revive":
			stats.Revives++
		case "reconnect":
			stats.Reconnects++
		}
	}
	return Capture(m, seal, source, witnesses), stats, nil
}

func denseInputs(m *game.Match) []game.Command {
	finish := m.Storm.Phases[4].Center
	commands := make([]game.Command, 0, len(m.Players))
	for _, p := range m.Players {
		if p.Status == game.Out {
			continue
		}
		// Stagger 64 approaches inside a 16-unit circle before combat resumes.
		dx := float64((int(p.ID)-1)%8)*2 - 7
		dz := float64((int(p.ID)-1)/8)*2 - 7
		goal := finish.Add(game.Vec{X: dx, Z: dz})
		c := game.Command{Player: p.ID, Seq: p.Seq + 1, Yaw: p.Yaw}
		switch p.Status {
		case game.Carrier:
			c.Jump = p.At.Sub(goal).Len() < 56+float64(p.ID%7) || m.Tick >= 67
		case game.Gliding:
			step := goal.Sub(p.At).Mul(1 / 1.4)
			if step.Len() > 1 {
				step = step.Unit()
			}
			c.X, c.Z = step.X, step.Z
		default:
			step := fixtureMove(m.World, p.At, goal)
			c.X, c.Z = step.X, step.Z
			c.Ping = (m.Tick+int(p.ID)*6)%120 == 0
		}
		commands = append(commands, c)
	}
	return commands
}

func percentile95(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	slices.Sort(values)
	return values[(len(values)*95-1)/100]
}

func RunCampaign(dir, source string) (Campaign, error) {
	out := Campaign{Version: game.Protocol, Source: source, Platform: runtime.GOOS + "/" + runtime.GOARCH, Go: runtime.Version()}
	for group := 1; group <= 4; group++ {
		cfg := game.Config{Version: game.Protocol, Group: group, Size: group * 6, Preset: game.Rapid, MapSeed: 172403, BotStyle: "mixed"}
		e, metrics, err := Demo(cfg, 919+uint64(group), source, false)
		if err != nil {
			return out, err
		}
		if err = Verify(e, source, nil); err != nil {
			return out, fmt.Errorf("mode %d: %w", group, err)
		}
		if err = Write(filepath.Join(dir, fmt.Sprintf("group-%d.replay.json", group)), e); err != nil {
			return out, err
		}
		out.Matches = append(out.Matches, metrics)
		for _, seed := range []uint64{242, 708} {
			trial := BotTrial{Group: group, Seed: seed}
			cfg.BotStyle = "adaptive"
			_, trial.Adaptive, err = Demo(cfg, seed, source, false)
			if err != nil {
				return out, err
			}
			cfg.BotStyle = "direct"
			_, trial.Direct, err = Demo(cfg, seed, source, false)
			if err != nil {
				return out, err
			}
			out.Trials = append(out.Trials, trial)
		}
	}
	balance, err := runBalance(dir, source)
	if err != nil {
		return out, err
	}
	out.Balance = balance
	cfg := game.Config{Version: game.Protocol, Group: 4, Size: 64, Preset: game.Rapid, MapSeed: 172403, BotStyle: "mixed"}
	e, metrics, err := Demo(cfg, 919, source, true)
	if err != nil {
		return out, err
	}
	if err = Verify(e, source, nil); err != nil {
		return out, fmt.Errorf("load replay: %w", err)
	}
	if err = Write(filepath.Join(dir, "load-64.replay.json"), e); err != nil {
		return out, err
	}
	out.Load = metrics
	out.Contention, err = RunContention(25000)
	if err != nil {
		return out, err
	}
	finale, observed, err := RunFinale(source)
	if err != nil {
		return out, err
	}
	out.Finale = observed
	if err = Write(filepath.Join(dir, "dense-finale.replay.json"), finale); err != nil {
		return out, err
	}
	out.Negative, err = NegativeControls(finale, source)
	if err != nil {
		return out, err
	}
	return out, Write(filepath.Join(dir, "campaign.json"), out)
}

func NegativeControls(e Envelope, source string) (map[string]string, error) {
	mutations := []struct {
		name   string
		change func(*Replay) bool
	}{
		{"changed-storm-seed", func(r *Replay) bool { r.StormSeed++; return true }},
		{"duplicated-loot", func(r *Replay) bool {
			for i, event := range r.Events {
				if event.Kind == "pickup" {
					r.Events = slices.Insert(r.Events, i, event)
					return true
				}
			}
			return false
		}},
		{"invented-revive", func(r *Replay) bool {
			i := len(r.Events) - 1
			r.Events = slices.Insert(r.Events, i, game.Event{Tick: r.Result.Tick, Kind: "revive", Actor: 1, Target: 2, Amount: 36})
			return true
		}},
		{"future-view-leak", func(r *Replay) bool {
			if len(r.Witnesses) == 0 {
				return false
			}
			i := 0
			for j, w := range r.Witnesses {
				if w.View.Self.Status == game.Out {
					i = j
					break
				}
			}
			r.Witnesses[i].View.Nearby = append(r.Witnesses[i].View.Nearby, game.Contact{ID: game.ID(len(r.Roster)), At: game.Vec{X: 420, Z: 410}, Status: game.Active})
			return true
		}},
		{"changed-winner", func(r *Replay) bool { r.Result.Team++; return true }},
	}
	results := map[string]string{}
	canonical, _ := json.Marshal(e.Replay)
	for _, m := range mutations {
		var r Replay
		if err := json.Unmarshal(canonical, &r); err != nil {
			return results, err
		}
		if !m.change(&r) {
			return results, fmt.Errorf("negative control %s had no target", m.name)
		}
		changed := Wrap(r)
		if changed.Digest == e.Digest {
			return results, fmt.Errorf("negative control %s did not change payload", m.name)
		}
		err := Verify(changed, source, nil)
		if err == nil {
			return results, fmt.Errorf("accepted semantic negative %s", m.name)
		}
		results[m.name] = err.Error()
	}
	return results, nil
}
