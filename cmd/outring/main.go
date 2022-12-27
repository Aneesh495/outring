package main

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Aneesh495/outring/internal/evidence"
	"github.com/Aneesh495/outring/internal/game"
	"github.com/Aneesh495/outring/internal/lobby"
)

var source = "working-tree"
var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		args = []string{"serve"}
	}
	switch args[0] {
	case "serve":
		return serve(args[1:])
	case "demo":
		return demo(args[1:])
	case "acceptance":
		return acceptance(args[1:])
	case "verify":
		return verify(args[1:])
	case "map":
		return mapAudit(args[1:])
	case "version", "--version":
		fmt.Printf("Outring %s (%s)\n", version, source)
		return nil
	case "help", "--help", "-h":
		fmt.Println("outring serve | demo | acceptance | verify | map | version")
		return nil
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func serve(args []string) error {
	f := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := f.String("bind", "127.0.0.1:8080", "HTTP listener address")
	dir := f.String("data", "run/matches", "completed replay archive")
	if err := f.Parse(args); err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	rooms, err := lobby.New(ctx, *dir, source)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: rooms.Handler(), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second,
		WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	fmt.Printf("Outring %s | http://%s | %s\n", version, listener.Addr(), *dir)
	go func() {
		<-ctx.Done()
		stop, done := context.WithTimeout(context.Background(), 3*time.Second)
		defer done()
		_ = server.Shutdown(stop)
	}()
	err = server.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func demo(args []string) error {
	f := flag.NewFlagSet("demo", flag.ContinueOnError)
	group := f.Int("group", 4, "players per team")
	size := f.Int("size", 16, "total slots")
	seed := f.Uint64("seed", 919, "fixture storm seed")
	out := f.String("out", "run/demo.replay.json", "output path")
	if err := f.Parse(args); err != nil {
		return err
	}
	cfg := game.Config{Version: game.Protocol, Group: *group, Size: *size, Preset: game.Rapid, MapSeed: 172403, BotStyle: "mixed"}
	capture, metrics, err := evidence.Demo(cfg, *seed, source, false)
	if err != nil {
		return err
	}
	if err = evidence.Verify(capture, source, nil); err != nil {
		return err
	}
	if err = evidence.Write(*out, capture); err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(metrics)
}

func acceptance(args []string) error {
	f := flag.NewFlagSet("acceptance", flag.ContinueOnError)
	out := f.String("out", "run/evidence", "output directory")
	if err := f.Parse(args); err != nil {
		return err
	}
	c, err := evidence.RunCampaign(*out, source)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(c)
}

func verify(args []string) error {
	f := flag.NewFlagSet("verify", flag.ContinueOnError)
	want := f.String("source", "", "require an exact source revision")
	signer := f.String("signer", "", "require this Ed25519 public key in hex")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 1 {
		return errors.New("usage: outring verify [-source SHA] [-signer HEX] replay.json")
	}
	var public ed25519.PublicKey
	if *signer != "" {
		b, err := hex.DecodeString(*signer)
		if err != nil || len(b) != ed25519.PublicKeySize {
			return errors.New("invalid public key")
		}
		public = b
	}
	e, err := evidence.Read(f.Arg(0))
	if err != nil {
		return err
	}
	if err = evidence.Verify(e, *want, public); err != nil {
		return err
	}
	fmt.Printf("Verified %s | source %s | %d ticks | team %d | %s\n", filepath.Base(f.Arg(0)), e.Replay.Source, e.Replay.Result.Tick, e.Replay.Result.Team, e.Replay.Result.Reason)
	return nil
}

func mapAudit(args []string) error {
	f := flag.NewFlagSet("map", flag.ContinueOnError)
	seed := f.Uint64("seed", 172403, "map seed")
	if err := f.Parse(args); err != nil {
		return err
	}
	w := game.NewWorld(*seed)
	b := game.Biomes()
	count := [4]int{}
	rarities := [4]map[game.Rarity]int{}
	for i := range rarities {
		rarities[i] = map[game.Rarity]int{game.Field: 0, game.Refined: 0, game.Radiant: 0}
	}
	for _, i := range w.Items() {
		index := game.BiomeAt(i.At)
		count[index]++
		rarities[index][i.Rarity]++
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"seed": *seed, "biomes": b, "cacheCounts": count, "rarityByBiome": rarities, "chunks": game.Chunks * game.Chunks})
}
