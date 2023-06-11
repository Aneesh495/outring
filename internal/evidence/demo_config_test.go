package evidence

import (
	"strings"
	"testing"

	"github.com/Aneesh495/outring/internal/game"
)

func TestDemoRejectsInvalidGroupBeforeBuildingRoster(t *testing.T) {
	for _, cfg := range []game.Config{
		{Version: game.Protocol, Group: 0, Size: 16, Preset: game.Rapid, MapSeed: 172403, BotStyle: "mixed"},
		{Version: game.Protocol, Group: -1, Size: 16, Preset: game.Rapid, MapSeed: 172403, BotStyle: "mixed"},
		{Version: game.Protocol, Group: 4, Size: 0, Preset: game.Rapid, MapSeed: 172403, BotStyle: "mixed"},
	} {
		_, _, err := Demo(cfg, 919, "test", false)
		if err == nil {
			t.Fatalf("group %d size %d: expected a validation error", cfg.Group, cfg.Size)
		}
		if !strings.Contains(err.Error(), "requires 2 to 64 slots") {
			t.Fatalf("group %d size %d: unexpected error %v", cfg.Group, cfg.Size, err)
		}
	}
}

func TestDemoAcceptsDefaultConfiguration(t *testing.T) {
	cfg := game.Config{Version: game.Protocol, Group: 4, Size: 16, Preset: game.Rapid, MapSeed: 172403, BotStyle: "mixed"}
	if _, _, err := Demo(cfg, 919, "test", false); err != nil {
		t.Fatal(err)
	}
}
