package game

import "math"

const surfaceStep = 4
const corners = ChunkSize/surfaceStep + 1

type Biome struct {
	Name        string `json:"name"`
	Location    Vec    `json:"location"`
	Tint        string `json:"tint"`
	Description string `json:"description"`
}

var biomes = [4]Biome{
	{"Glass Fen", Vec{146, 147}, "#75bfa0", "Reed islands and drowned signal posts"},
	{"Cinder Bluffs", Vec{366, 149}, "#d29270", "Rust terraces around the kiln"},
	{"Basalt Garden", Vec{145, 364}, "#91a5b6", "Dark columns and low gullies"},
	{"Sunspoke Dunes", Vec{365, 370}, "#d8bb78", "Open ridges around the solar comb"},
}

type Object struct {
	At      Vec `json:"at"`
	W, H, D float64
	Style   string `json:"style"`
}
type Chunk struct {
	X       int       `json:"x"`
	Z       int       `json:"z"`
	Biome   int       `json:"biome"`
	Heights []float64 `json:"heights"`
	Objects []Object  `json:"objects"`
}
type World struct {
	Seed    uint64
	Terrain [Chunks][Chunks]Chunk
	items   []Item
}

func Mix(n uint64) uint64 {
	n = (n ^ (n >> 30)) * 0xbf58476d1ce4e5b9
	n = (n ^ (n >> 27)) * 0x94d049bb133111eb
	return n ^ (n >> 31)
}
func fraction(n uint64) float64 { return float64(Mix(n)>>40) / (1 << 24) }

func Biomes() [4]Biome { return biomes }

func BiomeAt(p Vec) int {
	b := 0
	if p.X >= MapSize/2 {
		b++
	}
	if p.Z >= MapSize/2 {
		b += 2
	}
	return b
}

func Cell(p Vec) (int, int) {
	return int(bound(math.Floor(p.X/ChunkSize), 0, Chunks-1)),
		int(bound(math.Floor(p.Z/ChunkSize), 0, Chunks-1))
}

func NewWorld(seed uint64) *World {
	w := &World{Seed: seed}
	for z := 0; z < Chunks; z++ {
		for x := 0; x < Chunks; x++ {
			w.generate(x, z)
		}
	}
	for b, landmark := range biomes {
		x, z := Cell(landmark.Location)
		c := &w.Terrain[z][x]
		styles := [4]string{"signal", "kiln", "monolith", "spoke"}
		for i := -1; i <= 1; i++ {
			pos := landmark.Location.Add(Vec{float64(i * 6), float64(i*i) * 3})
			c.Objects = append(c.Objects, Object{pos, 2.8, 9 - float64(i*i*3), 3.4, styles[b]})
		}
	}
	return w
}

func (w *World) surface(x, z float64) float64 {
	d := math.Hypot(x-256, z-256)
	coast := bound((242-d)/27, -0.33, 1)
	r0 := 3.2*math.Sin((x+z)/37) + 2.4*math.Cos(z/21-x/42)
	r1 := 17 + 6.5*math.Sin(x/23) + 5*math.Cos(z/17)
	r2 := 12 + 6.1*math.Sin((x+z)/26) + 4.6*math.Sin(z/15)
	r3 := 9 + 7.2*math.Cos(x/19+z/32) + 2*math.Cos(z/15)
	t := bound((x-228)/56, 0, 1)
	u := bound((z-228)/56, 0, 1)
	top := (1-t)*(6+r0) + t*r1
	bottom := (1-t)*r2 + t*r3
	ripple := (fraction(w.Seed+uint64(x)*821+uint64(z)*1291) - 0.5) * 1.15
	return quantize((top*(1-u)+bottom*u+ripple)*coast - (1-coast)*1.35)
}

func (w *World) generate(x, z int) {
	c := Chunk{X: x, Z: z, Biome: BiomeAt(Vec{float64(x * ChunkSize), float64(z * ChunkSize)}),
		Heights: make([]float64, 0, corners*corners), Objects: []Object{}}
	for j := 0; j < corners; j++ {
		for i := 0; i < corners; i++ {
			c.Heights = append(c.Heights, w.surface(float64(x*ChunkSize+i*surfaceStep), float64(z*ChunkSize+j*surfaceStep)))
		}
	}
	key := w.Seed ^ Mix(uint64(z*Chunks+x+1))
	point := func(i int) Vec {
		return Vec{float64(x*ChunkSize+3) + 26*fraction(key+uint64(i*7)),
			float64(z*ChunkSize+3) + 26*fraction(key+uint64(i*7+3))}
	}
	for i := 0; i < 5; i++ {
		p := point(i)
		if p.Sub(Vec{256, 256}).Len() > 226 {
			continue
		}
		styles := [4][]string{{"reeds", "tree", "tree"}, {"rock", "rock", "pylon"},
			{"basalt", "basalt", "tree"}, {"spoke", "scrub", "scrub"}}
		style := styles[c.Biome][i%3]
		h := 1.7 + 4.3*fraction(key+uint64(i+90))
		if style == "reeds" || style == "scrub" {
			h *= 0.5
		}
		c.Objects = append(c.Objects, Object{p, 2.1, h, 2.1, style})
	}
	for i := 5; i < 7; i++ {
		p := point(i)
		if p.Sub(Vec{256, 256}).Len() > 221 {
			continue
		}
		n := Mix(key + uint64(i))
		kinds := [7]Kind{Mend, Burst, Guard, Arc, Mend, Skip, Burst}
		// Exposed dune caches and contested landmarks have better odds.
		quality := int(n % 100)
		if c.Biome == 3 {
			quality += 6
		}
		if p.Sub(biomes[c.Biome].Location).Len() < 22 {
			quality += 9
		}
		var rarity Rarity = Field
		switch {
		case quality >= 94:
			rarity = Radiant
		case quality >= 68:
			rarity = Refined
		}
		w.items = append(w.items, Item{ID: ID(1 + len(w.items)), At: p, Kind: kinds[n%7], Rarity: rarity, Cached: true})
	}
	w.Terrain[z][x] = c
}

func (w *World) Items() []Item { return append([]Item(nil), w.items...) }

func (w *World) Height(p Vec) float64 {
	x, z := Cell(p)
	c := &w.Terrain[z][x]
	rx := bound((p.X-float64(x*ChunkSize))/surfaceStep, 0, corners-1)
	rz := bound((p.Z-float64(z*ChunkSize))/surfaceStep, 0, corners-1)
	i := min(int(rx), corners-2)
	j := min(int(rz), corners-2)
	u, v := rx-float64(i), rz-float64(j)
	a, b := c.Heights[j*corners+i], c.Heights[j*corners+i+1]
	d, e := c.Heights[(j+1)*corners+i], c.Heights[(j+1)*corners+i+1]
	if u+v <= 1 {
		return a + float64((b-a)*u) + float64((d-a)*v)
	}
	return e + float64((d-e)*(1-u)) + float64((b-e)*(1-v))
}

func (w *World) blocking(p Vec, y, pad float64) bool {
	x, z := Cell(p)
	for j := max(z-1, 0); j <= min(z+1, Chunks-1); j++ {
		for i := max(x-1, 0); i <= min(x+1, Chunks-1); i++ {
			for _, o := range w.Terrain[j][i].Objects {
				if o.Style == "reeds" || o.Style == "scrub" {
					continue
				}
				if math.Abs(o.At.X-p.X) < o.W/2+pad && math.Abs(o.At.Z-p.Z) < o.D/2+pad && y < w.Height(o.At)+o.H {
					return true
				}
			}
		}
	}
	return false
}

func (w *World) Walk(p, d Vec) Vec {
	for _, delta := range []Vec{{X: d.X}, {Z: d.Z}} {
		n := p.Add(delta)
		n = Vec{bound(n.X, 1, MapSize-1), bound(n.Z, 1, MapSize-1)}
		height := w.Height(n)
		if height-w.Height(p) < 0.85 && !w.blocking(n, height+0.5, 0.31) {
			p = Vec{quantize(n.X), quantize(n.Z)}
		}
	}
	return p
}

func (w *World) Visible(a Vec, ay float64, b Vec, by float64) bool {
	d := b.Sub(a)
	steps := max(1, int(math.Ceil(d.Len()/1.3)))
	for i := 1; i < steps; i++ {
		f := float64(i) / float64(steps)
		p, y := a.Add(d.Mul(f)), ay+(by-ay)*f
		if w.Height(p) > y || w.blocking(p, y, 0) {
			return false
		}
	}
	return true
}

func (w *World) Area(p Vec, r int) []Chunk {
	x, z := Cell(p)
	chunks := make([]Chunk, 0, (r*2+1)*(r*2+1))
	for j := max(0, z-r); j <= min(Chunks-1, z+r); j++ {
		for i := max(0, x-r); i <= min(Chunks-1, x+r); i++ {
			chunks = append(chunks, w.Terrain[j][i])
		}
	}
	return chunks
}
