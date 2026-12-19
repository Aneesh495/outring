package evidence

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"

	"github.com/Aneesh495/outring/internal/game"
)

const MaxReplay = 64 << 20

type Witness struct {
	Player game.ID       `json:"player"`
	Follow game.ID       `json:"follow"`
	View   game.Snapshot `json:"view"`
}

type Replay struct {
	Version   int           `json:"version"`
	Source    string        `json:"source"`
	Config    game.Config   `json:"config"`
	Roster    []game.Member `json:"roster"`
	Seal      game.Seal     `json:"seal"`
	StormSeed uint64        `json:"stormSeed"`
	Frames    []game.Frame  `json:"frames"`
	Events    []game.Event  `json:"events"`
	Witnesses []Witness     `json:"witnesses"`
	Final     []game.Player `json:"final"`
	Result    game.Result   `json:"result"`
}

type Envelope struct {
	Digest string `json:"sha256"`
	Replay Replay `json:"replay"`
}

func Capture(m *game.Match, seal game.Seal, source string, witnesses []Witness) Envelope {
	roster := make([]game.Member, len(m.Players))
	for i, p := range m.Players {
		roster[i] = p.Member
	}
	return Wrap(Replay{game.Protocol, source, m.Config, roster, seal, m.StormSeed, m.Frames, m.Events,
		witnesses, m.Players, *m.Result})
}

func Wrap(r Replay) Envelope {
	b, _ := json.Marshal(r)
	return Envelope{Digest: Digest(b), Replay: r}
}

func Digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func Verify(e Envelope, source string, public ed25519.PublicKey) error {
	r := e.Replay
	if r.Version != game.Protocol || len(r.Source) == 0 || (source != "" && r.Source != source) || Wrap(r).Digest != e.Digest {
		return errors.New("replay schema, source revision or payload digest mismatch")
	}
	if len(public) > 0 && !bytes.Equal(public, r.Seal.PublicKey) {
		return errors.New("storm signer differs from trusted key")
	}
	if err := r.Seal.Verify(r.Config, r.StormSeed); err != nil {
		return err
	}
	if err := verifyLedger(r); err != nil {
		return err
	}

	m, err := game.NewMatch(r.Config, r.Roster, r.StormSeed, nil)
	if err != nil {
		return err
	}
	if len(r.Frames) == 0 || len(r.Frames) > m.Storm.End || len(r.Frames) != r.Result.Tick {
		return errors.New("frame count does not match match clock")
	}
	witnesses := make(map[int][]Witness)
	for _, w := range r.Witnesses {
		if w.View.Tick < 0 || w.View.Tick > len(r.Frames) || m.Player(w.Player) == nil {
			return errors.New("invalid view witness")
		}
		witnesses[w.View.Tick] = append(witnesses[w.View.Tick], w)
	}
	check := func() error {
		for _, w := range witnesses[m.Tick] {
			actual := m.View(w.Player, w.Follow, nil, r.Seal)
			if !sameJSON(actual, w.View) {
				return fmt.Errorf("view witness differs at tick %d for %d", m.Tick, w.Player)
			}
		}
		return nil
	}
	if err = check(); err != nil {
		return err
	}
	for i, f := range r.Frames {
		if f.Tick != i+1 || m.Result != nil {
			return fmt.Errorf("unexpected frame at index %d", i)
		}
		m.Step(f, true)
		if !reflect.DeepEqual(m.Frames[i], f) {
			return fmt.Errorf("noncanonical input frame %d", f.Tick)
		}
		if err = check(); err != nil {
			return err
		}
	}
	if m.Result == nil || *m.Result != r.Result || !reflect.DeepEqual(m.Events, r.Events) || !sameJSON(m.Players, r.Final) {
		return errors.New("simulation disagrees with captured result, events or final state")
	}
	return nil
}

func sameJSON(a, b any) bool {
	aa, _ := json.Marshal(a)
	bb, _ := json.Marshal(b)
	return bytes.Equal(aa, bb)
}

func Read(path string) (Envelope, error) {
	f, err := os.Open(path)
	if err != nil {
		return Envelope{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Envelope{}, err
	}
	if !info.Mode().IsRegular() {
		return Envelope{}, errors.New("replay must be a regular file")
	}
	if info.Size() > MaxReplay {
		return Envelope{}, errors.New("replay exceeds file limit")
	}
	var e Envelope
	dec := json.NewDecoder(io.LimitReader(f, MaxReplay+1))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&e); err != nil {
		return e, err
	}
	var trailing json.RawMessage
	if err = dec.Decode(&trailing); err != io.EOF {
		return e, errors.New("trailing replay content")
	}
	return e, nil
}

func Write(path string, value any) error {
	// The temporary file lives beside its destination so readers cannot see a
	// partial transcript. An interrupted room is intentionally never resumed.
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".outring-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	// Match the read limit so an accepted archive can always be decoded later.
	if _, replay := value.(Envelope); replay {
		var data []byte
		data, err = json.Marshal(value)
		if err == nil && len(data) >= MaxReplay {
			err = errors.New("replay exceeds file limit")
		}
		if err == nil {
			_, err = f.Write(append(data, '\n'))
		}
	} else {
		err = json.NewEncoder(f).Encode(value)
	}
	if err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	return SyncDirectory(dir)
}

func SyncDirectory(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
