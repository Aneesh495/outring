package lobby

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"os"
	"path/filepath"
	"testing"

	"github.com/Aneesh495/outring/internal/evidence"
	"github.com/Aneesh495/outring/internal/game"
)

func TestRestartRecoversDurableArchive(t *testing.T) {
	dir := t.TempDir()
	s, err := New(context.Background(), dir, "original")
	if err != nil {
		t.Fatal(err)
	}
	cfg := game.Config{Version: 1, Group: 2, Size: 8, Preset: game.Rapid, MapSeed: 172403, BotStyle: "mixed"}
	env, _, err := evidence.Demo(cfg, 919, "original", false)
	if err != nil {
		t.Fatal(err)
	}
	r := env.Replay
	r.Seal = game.SignStorm(cfg, r.StormSeed, s.signing)
	for i := range r.Witnesses {
		r.Witnesses[i].View.Seal = r.Seal
	}
	env = evidence.Wrap(r)
	stage := func(code string, e evidence.Envelope) string {
		t.Helper()
		file := filepath.Join(dir, code+pendingSuffix)
		if err := evidence.Write(file, e); err != nil {
			t.Fatal(err)
		}
		return file
	}
	good, linked, bad, foreign, collision := "00000000000001", "00000000000002", "00000000000003", "00000000000004", "00000000000005"
	goodPending := stage(good, env)
	linkedPending := stage(linked, env)
	if err = os.Link(linkedPending, filepath.Join(dir, linked+".replay.json")); err != nil {
		t.Fatal(err)
	}
	badReplay := r
	badReplay.Result.Team++
	badPending := stage(bad, evidence.Wrap(badReplay))
	other, _, err := evidence.Demo(cfg, 919, "original", false)
	if err != nil {
		t.Fatal(err)
	}
	foreignPending := stage(foreign, other)
	collisionPending := stage(collision, env)
	collisionFinal := filepath.Join(dir, collision+".replay.json")
	sentinel := []byte("existing archive")
	if err = os.WriteFile(collisionFinal, sentinel, 0600); err != nil {
		t.Fatal(err)
	}
	resumed, err := New(context.Background(), dir, "replacement")
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{good, linked} {
		loaded, err := evidence.Read(filepath.Join(dir, code+".replay.json"))
		if err != nil {
			t.Fatal(err)
		}
		if err = evidence.Verify(loaded, "original", resumed.signing.Public().(ed25519.PublicKey)); err != nil {
			t.Fatal(err)
		}
		if loaded.Digest != env.Digest {
			t.Fatal("recovered archive changed")
		}
	}
	for _, file := range []string{goodPending, linkedPending} {
		if _, err = os.Stat(file); !os.IsNotExist(err) {
			t.Fatalf("published stage still present: %s", file)
		}
	}
	for _, file := range []string{badPending, foreignPending, collisionPending} {
		if _, err = os.Stat(file); err != nil {
			t.Fatal(err)
		}
	}
	for _, code := range []string{bad, foreign} {
		if _, err = os.Stat(filepath.Join(dir, code+".replay.json")); !os.IsNotExist(err) {
			t.Fatalf("unverified match published: %s", code)
		}
	}
	existing, err := os.ReadFile(collisionFinal)
	if err != nil || !bytes.Equal(existing, sentinel) {
		t.Fatalf("overwrote existing archive: %q", existing)
	}
	direct := "00000000000006"
	if err = resumed.save(direct, env); err != nil {
		t.Fatal(err)
	}
	if err = resumed.save(direct, env); err == nil {
		t.Fatal("second save replaced an existing archive")
	}
}
