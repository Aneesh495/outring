package game

import (
	"errors"
	"fmt"
	"math"
)

const (
	TickRate  = 20
	MapSize   = 512
	ChunkSize = 32
	Chunks    = MapSize / ChunkSize
	Vision    = 72
	Protocol  = 1
)

type ID int

type Vec struct {
	X float64 `json:"x"`
	Z float64 `json:"z"`
}

func (a Vec) Add(b Vec) Vec { return Vec{a.X + b.X, a.Z + b.Z} }
func (a Vec) Sub(b Vec) Vec { return Vec{a.X - b.X, a.Z - b.Z} }

// Force a rounded product before callers add coordinates. Go otherwise
// permits an inlined multiply and addition to fuse on some targets.
func (a Vec) Mul(f float64) Vec { return Vec{float64(a.X * f), float64(a.Z * f)} }
func (a Vec) Len() float64      { return math.Hypot(a.X, a.Z) }
func (a Vec) Unit() Vec {
	if n := a.Len(); n > 0 {
		return a.Mul(1 / n)
	}
	return Vec{}
}

func bound(f, min, max float64) float64 { return math.Max(min, math.Min(max, f)) }
func quantize(f float64) float64        { return math.Round(f*1000) / 1000 }
func finite(f float64) bool             { return !math.IsNaN(f) && !math.IsInf(f, 0) }
func direction(yaw float64) Vec         { return Vec{math.Sin(yaw), -math.Cos(yaw)} }

type CenterMode string

const (
	Standard CenterMode = "standard"
	Rapid    CenterMode = "rapid"
)

type Config struct {
	Version  int        `json:"version"`
	Group    int        `json:"group"`
	Size     int        `json:"size"`
	Preset   CenterMode `json:"preset"`
	MapSeed  uint64     `json:"mapSeed"`
	BotStyle string     `json:"botStyle"`
}

func (c Config) Validate() error {
	if c.Version != Protocol || c.Group < 1 || c.Group > 4 || c.Size > 64 || c.Size < 2*c.Group || c.Size%c.Group != 0 {
		return errors.New("version 1 requires 2 to 64 slots and at least two complete teams of 1 to 4")
	}
	if c.Preset != Standard && c.Preset != Rapid {
		return errors.New("unknown rules preset")
	}
	switch c.BotStyle {
	case "adaptive", "direct", "mixed", "mixed-swapped":
	default:
		return errors.New("unknown bot style")
	}
	return nil
}

func (c Config) AdaptiveBot(team int) bool {
	switch c.BotStyle {
	case "adaptive":
		return true
	case "mixed":
		return team%2 == 0
	case "mixed-swapped":
		return team%2 == 1
	default:
		return false
	}
}

type Status string

const (
	Carrier Status = "carrier"
	Gliding Status = "gliding"
	Active  Status = "active"
	Down    Status = "down"
	Out     Status = "out"
)

type Kind string

const (
	Burst Kind = "burst"
	Arc   Kind = "arc"
	Mend  Kind = "mend"
	Guard Kind = "guard"
	Skip  Kind = "skip"
)

type Rarity string

const (
	Field   Rarity = "field"
	Refined Rarity = "refined"
	Radiant Rarity = "radiant"
)

type Item struct {
	ID     ID     `json:"id"`
	Kind   Kind   `json:"kind"`
	Rarity Rarity `json:"rarity"`
	At     Vec    `json:"at"`
	Owner  ID     `json:"owner"`
	Cached bool   `json:"cached"`
	Used   bool   `json:"used"`
}

type Member struct {
	ID   ID     `json:"id"`
	Name string `json:"name"`
	Team int    `json:"team"`
	Bot  bool   `json:"bot"`
}

type Player struct {
	Member
	At        Vec     `json:"at"`
	Y         float64 `json:"y"`
	Yaw       float64 `json:"yaw"`
	Status    Status  `json:"status"`
	Energy    int     `json:"energy"`
	Shield    int     `json:"shield"`
	Inventory []ID    `json:"inventory"`
	Equipped  ID      `json:"equipped"`
	Connected bool    `json:"connected"`
	Seq       uint64  `json:"seq"`
	Tags      int     `json:"tags"`
	Revives   int     `json:"revives"`
	Outside   int     `json:"outside"`
	Looted    int     `json:"looted"`
	Visited   uint8   `json:"visited"`
	NextPulse int     `json:"-"`
	DownAt    int     `json:"-"`
	OfflineAt int     `json:"-"`
	last      Command
	lastAt    int
}

type Command struct {
	Player  ID      `json:"player"`
	Seq     uint64  `json:"seq"`
	X       float64 `json:"x"`
	Z       float64 `json:"z"`
	Yaw     float64 `json:"yaw"`
	Jump    bool    `json:"jump,omitempty"`
	Pulse   bool    `json:"pulse,omitempty"`
	Ping    bool    `json:"ping,omitempty"`
	Pick    ID      `json:"pick,omitempty"`
	Release ID      `json:"release,omitempty"`
	Use     ID      `json:"use,omitempty"`
	Equip   ID      `json:"equip,omitempty"`
	Revive  ID      `json:"revive,omitempty"`
}

func (c Command) Validate() error {
	if c.Player < 1 || c.Player > 64 || c.Seq == 0 || c.Seq > 9007199254740991 ||
		!finite(c.X) || !finite(c.Z) || !finite(c.Yaw) ||
		math.Abs(c.X) > 1 || math.Abs(c.Z) > 1 || math.Abs(c.Yaw) > math.Pi+0.000001 {
		return errors.New("invalid input player, sequence or vector")
	}
	for _, id := range []ID{c.Pick, c.Release, c.Use, c.Equip, c.Revive} {
		if id < 0 || id > 65535 {
			return errors.New("invalid target")
		}
	}
	return nil
}

type Presence struct {
	Player ID   `json:"player"`
	Online bool `json:"online"`
}

type Frame struct {
	Tick     int        `json:"tick"`
	Presence []Presence `json:"presence,omitempty"`
	Commands []Command  `json:"commands,omitempty"`
}

type Event struct {
	Tick   int    `json:"tick"`
	Kind   string `json:"kind"`
	Actor  ID     `json:"actor,omitempty"`
	Target ID     `json:"target,omitempty"`
	Item   ID     `json:"item,omitempty"`
	Amount int    `json:"amount,omitempty"`
	At     Vec    `json:"at"`
}

type Result struct {
	Tick   int    `json:"tick"`
	Team   int    `json:"team"`
	Reason string `json:"reason"`
}

func Roster(c Config, names []string) []Member {
	roster := make([]Member, c.Size)
	for i := range roster {
		roster[i] = Member{ID: ID(i + 1), Team: i/c.Group + 1, Bot: i >= len(names)}
		if i < len(names) {
			roster[i].Name = names[i]
		} else {
			roster[i].Name = fmt.Sprintf("Ranger %02d", i+1)
		}
	}
	return roster
}
