package evidence

import (
	"fmt"
	"path/filepath"

	"github.com/Aneesh495/outring/internal/game"
)

type BalanceTotals struct {
	Matches      int `json:"matches"`
	AdaptiveWins int `json:"adaptiveWins"`
	DirectWins   int `json:"directWins"`
	Draws        int `json:"draws"`
}

type balanceMatch struct {
	Group        int          `json:"group"`
	MapSeed      uint64       `json:"mapSeed"`
	StormSeed    uint64       `json:"stormSeed"`
	Assignment   string       `json:"assignment"`
	WinnerPolicy string       `json:"winnerPolicy"`
	Metrics      MatchMetrics `json:"metrics"`
	ReplayPath   string       `json:"replayPath"`
	Digest       string       `json:"digest"`
}

func runBalance(dir, source string) (BalanceTotals, error) {
	var totals BalanceTotals
	matches := []balanceMatch{}
	seeds := [8]uint64{101, 242, 413, 587, 708, 919, 1181, 1601}
	for group := 1; group <= 4; group++ {
		for i, seed := range seeds {
			for _, assignment := range []string{"mixed", "mixed-swapped"} {
				cfg := game.Config{Version: game.Protocol, Group: group, Size: group * 6, Preset: game.Rapid,
					MapSeed: 172403 + uint64(i%2), BotStyle: assignment}
				e, m, err := Demo(cfg, seed, source, false)
				if err != nil {
					return totals, err
				}
				if err = Verify(e, source, nil); err != nil {
					return totals, fmt.Errorf("bot pair group %d seed %d %s: %w", group, seed, assignment, err)
				}
				name := filepath.Join("balance", fmt.Sprintf("g%d-%d-%s.replay.json", group, seed, assignment))
				if err = Write(filepath.Join(dir, name), e); err != nil {
					return totals, err
				}
				winner := "draw"
				totals.Matches++
				switch {
				case m.Winner == 0:
					totals.Draws++
				case cfg.AdaptiveBot(m.Winner):
					winner = "adaptive"
					totals.AdaptiveWins++
				default:
					winner = "direct"
					totals.DirectWins++
				}
				matches = append(matches, balanceMatch{group, cfg.MapSeed, seed, assignment, winner, m, name, e.Digest})
			}
		}
	}
	report := struct {
		Source  string         `json:"source"`
		Totals  BalanceTotals  `json:"totals"`
		Matches []balanceMatch `json:"matches"`
	}{source, totals, matches}
	return totals, Write(filepath.Join(dir, "balance.json"), report)
}
