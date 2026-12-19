package lobby

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Aneesh495/outring/internal/game"
)

//go:embed web/*
var files embed.FS

type fault struct {
	Error string `json:"error"`
}

func send(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func fail(w http.ResponseWriter, status int, message string) { send(w, status, fault{message}) }

func decode(w http.ResponseWriter, r *http.Request, out any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return errors.New("JSON request required")
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	d.DisallowUnknownFields()
	if d.Decode(out) != nil {
		return errors.New("malformed request")
	}
	var rest json.RawMessage
	if d.Decode(&rest) != io.EOF {
		return errors.New("extra request content")
	}
	return nil
}

func (s *Server) Handler() http.Handler {
	web, _ := fs.Sub(files, "web")
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServer(http.FS(web)))
	preview := game.NewWorld(172403).Area(game.Vec{X: 217, Z: 228}, 2)
	mux.HandleFunc("GET /api/preview", func(w http.ResponseWriter, r *http.Request) { send(w, 200, preview) })
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		send(w, 200, map[string]any{"protocol": game.Protocol, "source": s.source, "tickRate": game.TickRate})
	})
	mux.HandleFunc("POST /api/rooms", s.newRoom)
	mux.HandleFunc("POST /api/rooms/{code}/join", s.joinRoom)
	mux.HandleFunc("GET /api/rooms/{code}/{action}", s.read)
	mux.HandleFunc("POST /api/rooms/{code}/{action}", s.change)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; style-src 'self' 'unsafe-inline'")
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host != r.Host || (u.Scheme != "http" && u.Scheme != "https") {
				fail(w, 403, "different origin")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) newRoom(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name   string      `json:"name"`
		Config game.Config `json:"config"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, 400, err.Error())
		return
	}
	entry, err := s.create(req.Config, req.Name)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	send(w, 201, entry)
}

func (s *Server) joinRoom(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := decode(w, r, &req); err != nil {
		fail(w, 400, err.Error())
		return
	}
	room := s.get(strings.ToLower(r.PathValue("code")))
	if room == nil {
		fail(w, 404, "room unavailable")
		return
	}
	entry, err := room.join(req.Name)
	if err != nil {
		fail(w, 409, err.Error())
		return
	}
	send(w, 201, entry)
}

func (s *Server) member(w http.ResponseWriter, r *http.Request) (*room, *session, string) {
	room := s.get(r.PathValue("code"))
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if room == nil || len(token) != 48 {
		fail(w, 401, "room session unavailable")
		return nil, nil, ""
	}
	room.mu.Lock()
	member := room.members[token]
	if member == nil || room.closed {
		room.mu.Unlock()
		fail(w, 401, "room session unavailable")
		return nil, nil, ""
	}
	member.seen = time.Now()
	room.touched = member.seen
	return room, member, token
}

func (s *Server) read(w http.ResponseWriter, r *http.Request) {
	room, member, token := s.member(w, r)
	if room == nil {
		return
	}
	action := r.PathValue("action")
	switch action {
	case "info":
		info := room.info(token)
		room.mu.Unlock()
		send(w, 200, info)
	case "view":
		if room.match == nil {
			room.mu.Unlock()
			fail(w, 409, "match has not started")
			return
		}
		follow, _ := strconv.Atoi(r.URL.Query().Get("follow"))
		v := room.match.View(member.id, game.ID(follow), room.index, room.seal)
		room.mu.Unlock()
		send(w, 200, v)
	case "chunks":
		if room.match == nil {
			room.mu.Unlock()
			fail(w, 409, "match has not started")
			return
		}
		world := room.match.World
		p := room.match.Player(member.id).At
		follow, _ := strconv.Atoi(r.URL.Query().Get("follow"))
		if room.match.Player(member.id).Status == game.Out {
			v := room.match.View(member.id, game.ID(follow), room.index, room.seal)
			if v.Focus != nil {
				p = v.Focus.At
			}
		}
		room.mu.Unlock()
		send(w, 200, world.Area(p, 2))
	case "archive":
		path := room.saved
		name := room.code
		room.mu.Unlock()
		if path == "" {
			fail(w, 409, "finished replay unavailable")
			return
		}
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=outring-%s.replay.json", name))
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, path)
	default:
		room.mu.Unlock()
		fail(w, 404, "unknown room resource")
	}
}

func (s *Server) change(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	var command game.Command
	if action == "input" {
		if err := decode(w, r, &command); err != nil {
			fail(w, 400, err.Error())
			return
		}
	}
	room, member, token := s.member(w, r)
	if room == nil {
		return
	}
	defer room.mu.Unlock()
	switch action {
	case "leave":
		if room.match != nil {
			fail(w, 409, "match already started")
			return
		}
		if token == room.host {
			room.closed = true
		} else {
			room.order[member.id-1] = ""
			delete(room.members, token)
		}
		send(w, 200, struct{}{})
	case "start":
		if token != room.host {
			fail(w, 403, "host required")
			return
		}
		if err := s.start(room); err != nil {
			fail(w, 409, err.Error())
			return
		}
		send(w, 200, room.info(token))
	case "presence":
		if room.match == nil || room.match.Result != nil {
			fail(w, 409, "match inactive")
			return
		}
		wanted := r.URL.Query().Get("online")
		if wanted != "true" && wanted != "false" {
			fail(w, 400, "invalid presence state")
			return
		}
		room.presence[member.id] = wanted == "true"
		if wanted == "false" {
			member.seen = time.Time{}
		}
		send(w, 202, struct{}{})
	case "input":
		if room.match == nil || room.match.Result != nil {
			fail(w, 409, "match inactive")
			return
		}
		p := room.match.Player(member.id)
		if command.Player != member.id || command.Validate() != nil {
			fail(w, 400, "invalid player input")
			return
		}
		if command.Seq <= p.Seq || command.Seq <= room.input[member.id].Seq {
			fail(w, 409, "stale input")
			return
		}
		if now := time.Now(); now.Sub(member.lastSubmit) < 20*time.Millisecond {
			fail(w, 429, "input rate exceeded")
			return
		} else {
			member.lastSubmit = now
		}
		room.input[member.id] = command
		send(w, 202, struct{}{})
	default:
		fail(w, 404, "unknown room action")
	}
}
