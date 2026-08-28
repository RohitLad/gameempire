package main

import (
	"log"
	"net/http"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
	"google.golang.org/protobuf/proto"

	"gameempire/games/slither"
	pb "gameempire/proto"
)

const (
	addr      = ":8080"
	tickEvery = 100 * time.Millisecond // ponytail: one global tick rate; per-game rate when a game needs different
	outQueue  = 64                    // outbound frames buffered before dropping a slow client
	readLimit = 1 << 14
)

// wire message types, shared with web/src/net.ts
const (
	msgJoin    = 1
	msgWelcome = 0x81
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(*http.Request) bool { return true }, // same-origin via vite proxy or static host; lock down when auth lands
}

func main() {
	events := make(chan event, 256)
	// ponytail: one global room per process; room registry + sharding when a second game or a full world arrives
	go runRoom(slither.New(), events, tickEvery)

	var nextID atomic.Uint32
	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		serveConn(conn, nextID.Add(1), events)
	})

	http.Handle("/", http.FileServer(http.Dir("web/dist"))) // built client; vite dev proxies /ws
	log.Printf("listening on %s (serving web/dist if built)", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

func serveConn(conn *websocket.Conn, id uint32, events chan<- event) {
	out := make(chan []byte, outQueue)
	done := make(chan struct{})
	send := func(b []byte) {
		select {
		case out <- b:
		default:
			conn.Close() // ponytail: drop slow clients rather than buffer unbounded; rate shaping later
		}
	}

	go func() { // writer: drains out, pings to keep the connection alive
		const deadline = 5 * time.Second
		ping := time.NewTicker(30 * time.Second)
		defer ping.Stop()
		for {
			select {
			case b := <-out:
				conn.SetWriteDeadline(time.Now().Add(deadline))
				if conn.WriteMessage(websocket.BinaryMessage, b) != nil {
					return
				}
			case <-ping.C:
				conn.SetWriteDeadline(time.Now().Add(deadline))
				if conn.WriteMessage(websocket.PingMessage, nil) != nil {
					return
				}
			case <-done:
				return
			}
		}
	}()

	defer func() {
		events <- event{kind: 'l', id: id}
		conn.Close()
		close(done)
	}()

	conn.SetReadLimit(readLimit)
	conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	})

	for {
		mt, data, err := conn.ReadMessage()
		if err != nil || mt != websocket.BinaryMessage || len(data) == 0 {
			return
		}
		switch data[0] {
		case msgJoin:
			name, err := parseName(data[1:])
			if err != nil {
				return
			}
			if w, err := proto.Marshal(&pb.Welcome{Id: id}); err == nil {
				select {
				case out <- append([]byte{msgWelcome}, w...):
				default:
				}
			}
			events <- event{kind: 'j', id: id, name: name, send: send}
		case slither.MsgInput:
			events <- event{kind: 'm', id: id, msgType: data[0], body: data[1:]}
		}
	}
}

func parseName(b []byte) (string, error) {
	var j pb.Join
	if err := proto.Unmarshal(b, &j); err != nil {
		return "", err
	}
	if j.Name == "" {
		return "anon", nil
	}
	if utf8.RuneCountInString(j.Name) > 16 {
		j.Name = string([]rune(j.Name)[:16])
	}
	return j.Name, nil
}
