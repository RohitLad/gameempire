package main

import "time"

// Room is the contract every game implements. All methods are called from a
// single goroutine (the room loop below), so games need no locks.
type Room interface {
	Join(id uint32, name string, send func([]byte))
	Leave(id uint32)
	Handle(id uint32, msgType byte, body []byte)
	Tick(now time.Time)
}

// event feeds the room loop from connection goroutines.
type event struct {
	kind    byte // 'j' join, 'm' message, 'l' leave
	id      uint32
	name    string
	msgType byte
	body    []byte
	send    func([]byte)
}

// runRoom is the actor loop: one goroutine owns the game state.
func runRoom(r Room, events <-chan event, tickEvery time.Duration) {
	ticker := time.NewTicker(tickEvery)
	defer ticker.Stop()
	for {
		select {
		case e := <-events:
			switch e.kind {
			case 'j':
				r.Join(e.id, e.name, e.send)
			case 'm':
				r.Handle(e.id, e.msgType, e.body)
			case 'l':
				r.Leave(e.id)
			}
		case now := <-ticker.C:
			r.Tick(now)
		}
	}
}
