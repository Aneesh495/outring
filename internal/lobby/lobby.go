package lobby

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Aneesh495/outring/internal/evidence"
	"github.com/Aneesh495/outring/internal/game"
)

const (
	roomLimit     = 4
	recapLimit    = 4
	archiveBudget = 256 << 20
	archiveLimit  = 120
)

type Server struct {
	mu        sync.Mutex
	archiveMu sync.Mutex
	rooms     map[string]*room
	ctx       context.Context
	dir       string
	source    string
	signing   ed25519.PrivateKey
}

type session struct {
	name       string
	id         game.ID
	seen       time.Time
	lastSubmit time.Time
}

type room struct {
	mu        sync.Mutex
	code      string
	host      string
	members   map[string]*session
	order     []string
	config    game.Config
	closed    bool
	touched   time.Time
	match     *game.Match
	seal      game.Seal
	index     *game.AreaIndex
	input     map[game.ID]game.Command
	presence  map[game.ID]bool
	witnesses []evidence.Witness
	saved     string
	saveErr   string
}

type Entry struct {
	Code   string  `json:"code"`
	Token  string  `json:"token"`
	Player game.ID `json:"player"`
}

type Info struct {
	Config  game.Config `json:"config"`
	Names   []string    `json:"names"`
	Host    bool        `json:"host"`
	Status  string      `json:"status"`
	Archive string      `json:"archive"`
}

func New(ctx context.Context, dir, source string) (*Server, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	keyPath := filepath.Join(dir, "signing.key")
	key, err := os.ReadFile(keyPath)
	if errors.Is(err, fs.ErrNotExist) {
		_, generated, e := ed25519.GenerateKey(rand.Reader)
		if e != nil {
			return nil, e
		}
		f, e := os.OpenFile(keyPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return nil, e
		}
		_, writeErr := f.Write(generated)
		syncErr := f.Sync()
		closeErr := f.Close()
		if e = errors.Join(writeErr, syncErr, closeErr); e != nil {
			return nil, e
		}
		key, err = generated, nil
	}
	if err != nil {
		return nil, err
	}
	if len(key) != ed25519.PrivateKeySize || !ed25519.PrivateKey(key).Equal(ed25519.NewKeyFromSeed(key[:ed25519.SeedSize])) {
		return nil, errors.New("invalid server signing key")
	}
	s := &Server{rooms: make(map[string]*room), ctx: ctx, dir: dir, source: source, signing: key}
	if err := s.recoverArchives(); err != nil {
		return nil, err
	}
	return s, nil
}

func name(raw string) (string, error) {
	n := strings.TrimSpace(raw)
	if len(n) < 1 || len(n) > 32 || !utf8.ValidString(n) {
		return "", errors.New("name must contain 1 to 32 UTF-8 bytes")
	}
	for _, r := range n {
		if unicode.IsControl(r) {
			return "", errors.New("name contains a control character")
		}
	}
	return n, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func randomSeed() uint64 {
	var b [8]byte
	rand.Read(b[:])
	return binary.LittleEndian.Uint64(b[:])
}

func (s *Server) create(cfg game.Config, raw string) (Entry, error) {
	n, err := name(raw)
	if err != nil {
		return Entry{}, err
	}
	if err = cfg.Validate(); err != nil {
		return Entry{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var live, recaps int
	var oldestRecap string
	var oldestTouch time.Time
	for code, r := range s.rooms {
		r.mu.Lock()
		settled := r.match != nil && r.match.Result != nil && (r.saved != "" || r.saveErr != "")
		stale := r.closed || (time.Since(r.touched) > 15*time.Minute && (r.match == nil || settled))
		if !stale && settled {
			recaps++
			if oldestRecap == "" || r.touched.Before(oldestTouch) || (r.touched.Equal(oldestTouch) && code < oldestRecap) {
				oldestRecap, oldestTouch = code, r.touched
			}
		} else if !stale {
			live++
		}
		r.mu.Unlock()
		if stale {
			delete(s.rooms, code)
		}
	}
	if live >= roomLimit {
		return Entry{}, errors.New("room capacity reached")
	}
	if recaps > recapLimit {
		delete(s.rooms, oldestRecap)
	}
	code, token := randomHex(7), randomHex(24)
	now := time.Now()
	r := &room{code: code, host: token, touched: now, config: cfg,
		members: map[string]*session{token: {name: n, id: 1, seen: now}}, order: []string{token},
		input: make(map[game.ID]game.Command), presence: make(map[game.ID]bool)}
	s.rooms[code] = r
	return Entry{code, token, 1}, nil
}

func (s *Server) get(code string) *room {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rooms[code]
}

func (r *room) join(raw string) (Entry, error) {
	n, err := name(raw)
	if err != nil {
		return Entry{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.match != nil || len(r.members) >= r.config.Size {
		return Entry{}, errors.New("room has started or reached capacity")
	}
	t := randomHex(24)
	slot := len(r.order)
	for i, token := range r.order {
		if token == "" {
			slot = i
			break
		}
	}
	id := game.ID(slot + 1)
	now := time.Now()
	r.touched = now
	if slot == len(r.order) {
		r.order = append(r.order, t)
	} else {
		r.order[slot] = t
	}
	r.members[t] = &session{name: n, id: id, seen: now}
	return Entry{r.code, t, id}, nil
}

func (r *room) info(token string) Info {
	info := Info{Config: r.config, Host: token == r.host, Status: "assembling", Names: []string{}}
	for _, t := range r.order {
		if t != "" {
			info.Names = append(info.Names, r.members[t].name)
		}
	}
	if r.match != nil {
		info.Status = "running"
		if r.match.Result != nil {
			info.Status = "complete"
		}
	}
	switch {
	case r.saved != "":
		info.Archive = "ready"
	case r.saveErr != "":
		info.Archive = "failed: " + r.saveErr
	case info.Status == "complete":
		info.Archive = "saving"
	}
	return info
}

func (s *Server) quota() error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	var total int64
	count := 0
	for _, d := range entries {
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".replay.json") {
			continue
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		count++
	}
	if total > archiveBudget-evidence.MaxReplay || count >= archiveLimit {
		return errors.New("replay storage quota reached")
	}
	return nil
}

func (s *Server) start(r *room) error {
	if r.match != nil {
		return errors.New("match already started")
	}
	s.archiveMu.Lock()
	err := s.quota()
	s.archiveMu.Unlock()
	if err != nil {
		return err
	}
	roster := game.Roster(r.config, nil)
	for _, t := range r.order {
		if t == "" {
			continue
		}
		p := r.members[t]
		roster[p.id-1].Bot = false
		roster[p.id-1].Name = p.name
	}
	seed := randomSeed()
	m, err := game.NewMatch(r.config, roster, seed, nil)
	if err != nil {
		return err
	}
	r.seal = game.SignStorm(r.config, seed, s.signing)
	r.match, r.index = m, m.Index()
	for _, member := range r.members {
		member.seen = time.Now()
	}
	r.witnesses = append(r.witnesses, evidence.Witness{Player: 1, View: m.View(1, 0, r.index, r.seal)})
	go s.run(r)
	return nil
}

func (s *Server) run(r *room) {
	ticker := time.NewTicker(time.Second / game.TickRate)
	defer ticker.Stop()
	nav := game.NewNavigator()
	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-ticker.C:
			r.mu.Lock()
			m := r.match
			f := game.Frame{Commands: m.BotInputs(nav)}
			for _, token := range r.order {
				if token == "" {
					continue
				}
				p := r.members[token]
				online := now.Sub(p.seen) < 5*time.Second
				if wanted, ok := r.presence[p.id]; ok {
					online = wanted
				}
				if m.Player(p.id).Connected != online {
					f.Presence = append(f.Presence, game.Presence{Player: p.id, Online: online})
				}
				if c, ok := r.input[p.id]; ok {
					f.Commands = append(f.Commands, c)
				}
			}
			clear(r.input)
			clear(r.presence)
			m.Step(f, true)
			r.index = m.Index()
			if m.Tick%240 == 0 || m.Result != nil {
				r.witnesses = append(r.witnesses, evidence.Witness{Player: 1, View: m.View(1, 0, r.index, r.seal)})
			}
			if m.Result == nil {
				r.mu.Unlock()
				continue
			}
			env := evidence.Capture(m, r.seal, s.source, r.witnesses)
			r.mu.Unlock()
			path := filepath.Join(s.dir, r.code+".replay.json")
			err := s.save(r.code, env)
			r.mu.Lock()
			if err == nil {
				r.saved = path
				m.Frames = nil
				r.witnesses = nil
			} else {
				log.Printf("save match %s: %v", r.code, err)
				r.saveErr = "write failed"
			}
			r.mu.Unlock()
			return
		}
	}
}
