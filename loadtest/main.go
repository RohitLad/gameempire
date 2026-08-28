// loadtest: N bot clients that join, wander, and measure snapshot latency
// (local receive time minus the server's snapshot timestamp).
package main

import (
	"flag"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"google.golang.org/protobuf/proto"

	pb "gameempire/proto"
)

const (
	msgJoin     = 1
	msgInput    = 2
	msgSnapshot = 0x82
)

func main() {
	addr := flag.String("addr", "localhost:8080", "")
	n := flag.Int("n", 100, "bot count")
	dur := flag.Duration("dur", 15*time.Second, "measurement window")
	flag.Parse()

	var mu sync.Mutex
	var lat []float64
	var frames, bytes, conns int64
	deadline := time.Now().Add(*dur)

	var wg sync.WaitGroup
	for i := 0; i < *n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c, _, err := websocket.DefaultDialer.Dial("ws://"+*addr+"/ws", nil)
			if err != nil {
				return
			}
			defer c.Close()
			mu.Lock()
			conns++
			mu.Unlock()

			j, _ := proto.Marshal(&pb.Join{Name: fmt.Sprintf("bot%05d", i)})
			if c.WriteMessage(websocket.BinaryMessage, append([]byte{msgJoin}, j...)) != nil {
				return
			}

			closed := make(chan struct{})
			go func() { // reader
				defer close(closed)
				for {
					_, data, err := c.ReadMessage()
					if err != nil || len(data) < 1 {
						return
					}
					if data[0] != msgSnapshot {
						continue
					}
					var s pb.Snapshot
					if proto.Unmarshal(data[1:], &s) != nil {
						continue
					}
					d := float64(time.Since(time.UnixMilli(int64(s.T))).Microseconds()) / 1000.0
					mu.Lock()
					lat = append(lat, d)
					frames++
					bytes += int64(len(data))
					mu.Unlock()
				}
			}()

			angle := rand.Float64() * 2 * math.Pi
			for {
				select {
				case <-closed:
					return
				case <-time.After(80 * time.Millisecond):
					if time.Now().After(deadline) {
						return
					}
					angle += rand.Float64()*0.4 - 0.2
					in, _ := proto.Marshal(&pb.Input{Angle: float32(angle)})
					if c.WriteMessage(websocket.BinaryMessage, append([]byte{msgInput}, in...)) != nil {
						return
					}
				}
			}
		}(i)
	}
	wg.Wait()

	mu.Lock()
	defer mu.Unlock()
	if len(lat) == 0 {
		fmt.Printf("bots=%d connected=%d NO SNAPSHOTS RECEIVED\n", *n, conns)
		return
	}
	sort.Float64s(lat)
	pct := func(p float64) float64 { return lat[int(float64(len(lat)-1)*p)] }
	secs := dur.Seconds()
	fmt.Printf("bots=%d connected=%d frames=%d (%.0f/s) recv=%.1f MB/s\n",
		*n, conns, frames, float64(frames)/secs, float64(bytes)/secs/1e6)
	fmt.Printf("latency ms: p50=%.1f p95=%.1f p99=%.1f max=%.1f\n",
		pct(0.5), pct(0.95), pct(0.99), lat[len(lat)-1])
}
