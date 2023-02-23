package lobby

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Aneesh495/outring/internal/game"
)

func TestLANAuthorizationAndRestart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	s, err := New(ctx, dir, "test-source")
	if err != nil {
		t.Fatal(err)
	}
	h := httptest.NewServer(s.Handler())
	defer h.Close()
	client := h.Client()
	call := func(method, path, token, wantOrigin string, body any, want int, value any) {
		t.Helper()
		data, _ := json.Marshal(body)
		req, err := http.NewRequest(method, h.URL+path, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if wantOrigin != "" {
			req.Header.Set("Origin", wantOrigin)
		}
		r, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if r.StatusCode != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, r.StatusCode, want, b)
		}
		if value != nil {
			if err = json.Unmarshal(b, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	config := game.Config{Version: 1, Group: 2, Size: 4, Preset: game.Rapid, MapSeed: 172403, BotStyle: "adaptive"}
	var host, guest, replacement Entry
	call("POST", "/api/rooms", "", "", map[string]any{"name": "Tern", "config": config}, 201, &host)
	prefix := "/api/rooms/" + host.Code + "/"
	call("POST", prefix+"join", "", "", map[string]string{"name": "Lark"}, 201, &guest)
	call("POST", prefix+"start", guest.Token, "", nil, 403, nil)
	call("POST", prefix+"start", host.Token, "http://different.invalid", nil, 403, nil)
	call("POST", prefix+"leave", guest.Token, "", nil, 200, nil)
	call("GET", prefix+"info", guest.Token, "", nil, 401, nil)
	call("POST", prefix+"join", "", "", map[string]string{"name": "Gull"}, 201, &replacement)
	if replacement.Player != guest.Player || replacement.Token == guest.Token {
		t.Fatal("seat was not safely recycled")
	}
	call("POST", prefix+"start", host.Token, "", nil, 200, nil)
	call("GET", prefix+"view", "", "", nil, 401, nil)
	call("POST", prefix+"input", host.Token, "", game.Command{Player: replacement.Player, Seq: 1}, 400, nil)
	call("POST", prefix+"input", host.Token, "", game.Command{Player: host.Player, Seq: 1, Jump: true}, 202, nil)
	call("POST", prefix+"input", replacement.Token, "", game.Command{Player: replacement.Player, Seq: 1, Jump: true}, 202, nil)
	deadline := time.Now().Add(2 * time.Second)
	for _, who := range []Entry{host, replacement} {
		for {
			var snap game.Snapshot
			call("GET", prefix+"view", who.Token, "", nil, 200, &snap)
			if snap.Self.Seq == 1 && snap.Self.Status == game.Gliding && snap.Seal.Commitment != "" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("deployment was not acknowledged: %+v", snap.Self)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	call("GET", prefix+"archive", host.Token, "", nil, 409, nil)
	call("GET", "/missing-art.glb", "", "", nil, 404, nil)
	r, err := client.Get(h.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(r.Body)
	r.Body.Close()
	if err != nil || !strings.Contains(string(body), "Play with bots") {
		t.Fatal("embedded client missing")
	}
	cancel()
	after, err := New(context.Background(), dir, "test-source")
	if err != nil || !bytes.Equal(s.signing, after.signing) {
		t.Fatal("legal restart changed signing identity")
	}
	if after.get(host.Code) != nil {
		t.Fatal("an in-progress match survived restart unexpectedly")
	}
}

func TestSettledRoomsDoNotUseLiveSlots(t *testing.T) {
	s, err := New(context.Background(), t.TempDir(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	cfg := game.Config{Version: 1, Group: 1, Size: 2, Preset: game.Rapid, MapSeed: 172403, BotStyle: "direct"}
	create := func() Entry {
		t.Helper()
		e, err := s.create(cfg, "Scout")
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	settle := func(e Entry) {
		r := s.get(e.Code)
		r.match = &game.Match{Result: &game.Result{Team: 1}}
		r.saved = e.Code + ".replay.json"
	}
	var first Entry
	for i := 0; i < roomLimit; i++ {
		e := create()
		if i == 0 {
			first = e
		}
	}
	if _, err = s.create(cfg, "Scout"); err == nil {
		t.Fatal("live room limit exceeded")
	}
	settle(first)
	next := create()
	if r := s.get(first.Code); r == nil || r.saved == "" {
		t.Fatal("archived room was removed to admit a new match")
	}
	for i := 0; i < 10; i++ {
		settle(next)
		next = create()
	}
	if len(s.rooms) > recapLimit+roomLimit {
		t.Fatal("finished rooms accumulated without a bound")
	}
}
