package game

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
)

type Seal struct {
	Commitment string `json:"commitment"`
	PublicKey  []byte `json:"publicKey"`
	Signature  []byte `json:"signature"`
}

func StormCommitment(c Config, seed uint64) string {
	encoded, _ := json.Marshal(c)
	preimage := append([]byte("outring-storm-v1\x00"), encoded...)
	preimage = binary.BigEndian.AppendUint64(preimage, seed)
	sum := sha256.Sum256(preimage)
	return hex.EncodeToString(sum[:])
}

func SignStorm(c Config, seed uint64, key ed25519.PrivateKey) Seal {
	commitment := StormCommitment(c, seed)
	return Seal{commitment, key.Public().(ed25519.PublicKey), ed25519.Sign(key, []byte(commitment))}
}

func (s Seal) Verify(c Config, seed uint64) error {
	if len(s.PublicKey) != ed25519.PublicKeySize ||
		s.Commitment != StormCommitment(c, seed) ||
		!ed25519.Verify(s.PublicKey, []byte(s.Commitment), s.Signature) {
		return errors.New("storm reveal does not match signed commitment")
	}
	return nil
}

type Circle struct {
	Center Vec     `json:"center"`
	Radius float64 `json:"radius"`
}

type Phase struct {
	Circle
	Announce int `json:"announce"`
	Shrink   int `json:"shrink"`
	Finish   int `json:"finish"`
}

type StormView struct {
	Circle
	Phase int    `json:"phase"`
	Next  *Phase `json:"next,omitempty"`
}

type Storm struct {
	Initial Circle
	Phases  []Phase
	End     int
}

func FlightEnd(c Config) int {
	if c.Preset == Rapid {
		return 90
	}
	return 180
}

func Schedule(c Config, seed uint64) Storm {
	storm := Storm{Initial: Circle{Vec{256, 256}, 229}}
	hold, shrink := 300, 220
	if c.Preset == Rapid {
		hold, shrink = 55, 85
	}
	now := FlightEnd(c) + 40
	prev := storm.Initial
	for i, radius := range []float64{161, 102, 58, 31, 13, 4, 0} {
		key := seed ^ Mix(uint64(i+1)*0xa0761d6478bd642f)
		magnitude := (prev.Radius - radius) * (0.18 + 0.53*fraction(key+1))
		center := prev.Center.Add(direction(fraction(key) * 6.283185307).Mul(magnitude))
		p := Phase{Circle{Vec{quantize(center.X), quantize(center.Z)}, radius}, now, now + hold, now + hold + shrink}
		storm.Phases = append(storm.Phases, p)
		prev = p.Circle
		now = p.Finish
	}
	storm.End = now + 20*TickRate
	return storm
}

func (s Storm) At(t int) StormView {
	prev := s.Initial
	for i, p := range s.Phases {
		if t < p.Announce {
			return StormView{Circle: prev, Phase: i}
		}
		if t < p.Finish {
			f := bound(float64(t-p.Shrink)/float64(p.Finish-p.Shrink), 0, 1)
			return StormView{Circle{prev.Center.Add(p.Center.Sub(prev.Center).Mul(f)), prev.Radius + float64((p.Radius-prev.Radius)*f)}, i, &p}
		}
		prev = p.Circle
	}
	return StormView{Circle: prev, Phase: len(s.Phases)}
}
