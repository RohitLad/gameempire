// Package slither is an authoritative slither.io-style game.
package slither

import (
	"math"
	"math/rand"
	"time"

	"google.golang.org/protobuf/proto"

	pb "gameempire/proto"
)

// Wire message types this game speaks (first framing byte). Keep in sync with web/src/net.ts.
const (
	MsgInput    = 2
	MsgSnapshot = 0x82
)

const (
	world      = 4000.0
	pointDist  = 8.0   // spacing between stored path points
	baseSpeed  = 170.0 // units / second
	boostSpeed = 340.0
	turnRate   = 4.2   // radians / second
	headR      = 11.0
	segR       = 9.0
	foodR      = 4.0
	startMass  = 16.0 // measured in path points
	minBoost   = 22.0
	boostBurn  = 5.0 // mass / second while boosting
	foodTarget = 900
	foodCap    = 3000
	viewR      = 1400.0 // snapshot radius
)

type vec struct{ x, y float64 }

type snake struct {
	id     uint32
	name   string
	x, y   float64
	angle  float64 // current heading
	target float64 // requested heading
	boost  bool
	mass   float64
	path   []vec // trailing points, newest first
	last   vec   // most recently committed path point
	dead   bool
	send   func([]byte)
}

// Game implements server.Room. All methods run on the room goroutine: no locks.
type Game struct {
	snakes map[uint32]*snake
	food   []vec
	lastT  time.Time
}

func New() *Game {
	g := &Game{snakes: make(map[uint32]*snake)}
	for i := 0; i < foodTarget; i++ {
		g.food = append(g.food, randPos())
	}
	return g
}

func randPos() vec { return vec{rand.Float64() * world, rand.Float64() * world} }

func (g *Game) Join(id uint32, name string, send func([]byte)) {
	s := &snake{id: id, name: name, send: send}
	g.spawn(s)
	g.snakes[id] = s
}

func (g *Game) Leave(id uint32) { delete(g.snakes, id) }

func (g *Game) Handle(id uint32, msgType byte, body []byte) {
	if msgType != MsgInput {
		return
	}
	s := g.snakes[id]
	if s == nil || s.dead {
		return
	}
	var in pb.Input
	if proto.Unmarshal(body, &in) != nil {
		return
	}
	s.target = float64(in.Angle)
	s.boost = in.Boost
}

func (g *Game) Tick(now time.Time) {
	if g.lastT.IsZero() {
		g.lastT = now
		return
	}
	dt := now.Sub(g.lastT).Seconds()
	g.lastT = now
	if dt <= 0 || dt > 1 {
		return
	}
	g.step(dt)
	g.snapshot()
}

func (g *Game) spawn(s *snake) {
	s.x = world/4 + rand.Float64()*world/2
	s.y = world/4 + rand.Float64()*world/2
	s.angle = rand.Float64() * 2 * math.Pi
	s.target = s.angle
	s.mass = startMass
	s.boost = false
	s.dead = false
	s.last = vec{s.x - math.Cos(s.angle)*pointDist, s.y - math.Sin(s.angle)*pointDist}
	s.path = make([]vec, 0, int(startMass)+8)
	for i := 1; i <= int(startMass); i++ {
		s.path = append(s.path, vec{s.x - math.Cos(s.angle)*pointDist*float64(i), s.y - math.Sin(s.angle)*pointDist*float64(i)})
	}
}

func (g *Game) step(dt float64) {
	var died []*snake

	for _, s := range g.snakes {
		if s.dead {
			continue
		}
		// turn toward requested heading, clamped
		d := wrap(s.target - s.angle)
		if m := turnRate * dt; d > m {
			d = m
		} else if d < -m {
			d = -m
		}
		s.angle = wrap(s.angle + d)

		speed := baseSpeed
		if s.boost && s.mass > minBoost {
			speed = boostSpeed
			s.mass -= boostBurn * dt
		}
		s.x += math.Cos(s.angle) * speed * dt
		s.y += math.Sin(s.angle) * speed * dt

		if s.x < headR || s.y < headR || s.x > world-headR || s.y > world-headR {
			s.dead = true
			died = append(died, s)
			continue
		}

		// commit path points behind the head
		for dist2(s.x, s.y, s.last.x, s.last.y) >= pointDist*pointDist {
			a := math.Atan2(s.y-s.last.y, s.x-s.last.x)
			s.last.x += math.Cos(a) * pointDist
			s.last.y += math.Sin(a) * pointDist
			s.path = append(s.path, vec{})
			copy(s.path[1:], s.path)
			s.path[0] = s.last
		}
		if n := int(s.mass); len(s.path) > n {
			s.path = s.path[:n]
		}
	}

	// eat food
	// ponytail: brute-force O(food x snakes); spatial hash when worlds pass ~100 players
	keep := g.food[:0]
	for _, f := range g.food {
		eaten := false
		for _, s := range g.snakes {
			if !s.dead && dist2(s.x, s.y, f.x, f.y) < (headR+foodR)*(headR+foodR) {
				s.mass++
				eaten = true
				break
			}
		}
		if !eaten {
			keep = append(keep, f)
		}
	}
	g.food = keep

	// head vs other snakes' bodies
	// ponytail: brute-force O(n^2 x path); spatial hash at ~100 snakes/world
	wasDead := make(map[*snake]bool, len(died))
	for _, s := range died {
		wasDead[s] = true
	}
	hitR2 := (headR + segR) * (headR + segR)
	for _, a := range g.snakes {
		if wasDead[a] {
			continue
		}
		for _, b := range g.snakes {
			if a == b || wasDead[b] {
				continue
			}
			for _, p := range b.path {
				if dist2(a.x, a.y, p.x, p.y) < hitR2 {
					a.dead = true
					died = append(died, a)
					break
				}
			}
			if a.dead {
				break
			}
		}
	}

	// dead snakes become food
	for _, s := range died {
		for i, p := range s.path {
			if i%2 == 0 && len(g.food) < foodCap {
				g.food = append(g.food, vec{p.x + rand.Float64()*8 - 4, p.y + rand.Float64()*8 - 4})
			}
		}
		s.path = nil
	}
	for len(g.food) < foodTarget {
		g.food = append(g.food, randPos())
	}
}

// snapshot sends each player their viewport.
// ponytail: full snapshot per player per tick, no delta compression; add deltas when bandwidth per viewport measurably hurts.
func (g *Game) snapshot() {
	t := uint64(time.Now().UnixMilli())
	viewR2 := viewR * viewR
	for _, me := range g.snakes {
		snap := &pb.Snapshot{
			T:  t,
			Me: &pb.Me{X: float32(me.x), Y: float32(me.y), Angle: float32(me.angle), Mass: float32(me.mass), Alive: !me.dead},
		}
		for _, o := range g.snakes {
			if o.dead {
				continue
			}
			// ponytail: viewport on heads only; long tails can pop in at the edge — bbox test if it looks bad
			if dist2(me.x, me.y, o.x, o.y) > viewR2 {
				continue
			}
			ps := &pb.Snake{Id: o.id, Name: o.name, Angle: float32(o.angle), Mass: float32(o.mass), X: float32(o.x), Y: float32(o.y)}
			ps.Points = make([]*pb.Point, len(o.path))
			for i, p := range o.path {
				ps.Points[i] = &pb.Point{X: int32(math.Round(p.x)), Y: int32(math.Round(p.y))}
			}
			snap.Snakes = append(snap.Snakes, ps)
		}
		for _, f := range g.food {
			if dist2(me.x, me.y, f.x, f.y) < viewR2 {
				snap.Food = append(snap.Food, &pb.Point{X: int32(f.x), Y: int32(f.y)})
			}
		}
		if b, err := proto.Marshal(snap); err == nil {
			me.send(append([]byte{MsgSnapshot}, b...))
		}
	}
}

func wrap(a float64) float64 {
	for a > math.Pi {
		a -= 2 * math.Pi
	}
	for a < -math.Pi {
		a += 2 * math.Pi
	}
	return a
}

func dist2(x1, y1, x2, y2 float64) float64 {
	dx, dy := x1-x2, y1-y2
	return dx*dx + dy*dy
}
