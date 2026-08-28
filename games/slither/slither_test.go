package slither

import (
	"math"
	"testing"
)

func newTestSnake(id uint32, x, y, angle float64) *snake {
	s := &snake{id: id, mass: 30, send: func([]byte) {}}
	s.x, s.y = x, y
	s.angle, s.target = angle, angle
	s.last = vec{x - math.Cos(angle)*pointDist, y - math.Sin(angle)*pointDist}
	for i := 1; i <= 30; i++ {
		s.path = append(s.path, vec{x - math.Cos(angle)*pointDist*float64(i), y - math.Sin(angle)*pointDist*float64(i)})
	}
	return s
}

func TestHeadOnCollisionKillsBoth(t *testing.T) {
	g := New()
	a := newTestSnake(1, 2000, 2000, 0)           // heading +x
	b := newTestSnake(2, 2000+100, 2000, math.Pi) // heading -x
	g.snakes[1] = a
	g.snakes[2] = b
	for i := 0; i < 40; i++ {
		g.step(0.1)
	}
	if !a.dead || !b.dead {
		t.Fatalf("expected both dead, got a=%v b=%v", a.dead, b.dead)
	}
	if len(g.food) <= foodTarget {
		t.Fatal("dead snakes should drop food")
	}
}

func TestTurnRateClamped(t *testing.T) {
	g := New()
	s := newTestSnake(1, 2000, 2000, 0)
	s.target = math.Pi
	g.snakes[1] = s
	g.step(0.1)
	if s.angle > turnRate*0.1+1e-9 || s.angle < 0 {
		t.Fatalf("angle %v exceeded turn clamp %v", s.angle, turnRate*0.1)
	}
}

func TestEatFoodGrowsAndRespawns(t *testing.T) {
	g := New()
	s := newTestSnake(1, 2000, 2000, 0)
	g.snakes[1] = s
	g.food = []vec{{2010, 2000}}
	g.step(0.1)
	if s.mass != 31 {
		t.Fatalf("expected mass 31, got %v", s.mass)
	}
	if len(g.food) != foodTarget {
		t.Fatalf("expected food topped up to %d, got %d", foodTarget, len(g.food))
	}
}

func TestWallKills(t *testing.T) {
	g := New()
	s := newTestSnake(1, world-20, 2000, 0)
	g.snakes[1] = s
	g.step(0.1)
	if !s.dead {
		t.Fatal("expected wall death")
	}
}
