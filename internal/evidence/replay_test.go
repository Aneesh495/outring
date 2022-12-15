package evidence

import (
	"path/filepath"
	"testing"

	"github.com/Aneesh495/outring/internal/game"
)

func TestContention100000(t *testing.T) {
	r, err := RunContention(25000)
	if err != nil {
		t.Fatal(err)
	}
	if r.Transitions != 100000 || r.Duplicates != 0 || r.Reconnects != 25000 {
		t.Fatalf("%+v", r)
	}
	t.Logf("verified %d model transitions, %d contested pickups, %d reconnects", r.Transitions, r.ContestedPickups, r.Reconnects)
}

func TestReplayAndMutations(t *testing.T) {
	c := game.Config{Version: 1, Group: 2, Size: 12, Preset: game.Rapid, MapSeed: 172403, BotStyle: "mixed"}
	e, _, err := Demo(c, 921, "test-fixture", false)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "game.replay.json")
	if err = Write(file, e); err != nil {
		t.Fatal(err)
	}
	read, err := Read(file)
	if err != nil {
		t.Fatal(err)
	}
	if err = Verify(read, "test-fixture", e.Replay.Seal.PublicKey); err != nil {
		t.Fatal(err)
	}
	if err = Verify(read, "other-source", nil); err == nil {
		t.Fatal("accepted a different revision")
	}
	controls, err := NegativeControls(read, "test-fixture")
	if err != nil || len(controls) != 5 {
		t.Fatalf("%+v %v", controls, err)
	}
}
