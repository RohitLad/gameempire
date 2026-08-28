# GameEmpire

A blazingly fast, **generic, authoritative multiplayer game server** in Go, built to host a large library of quickly-produced web games — agar.io/slither.io-style .io games first, 3D shooters later — with a shared platform contract instead of per-game servers.

This README is the project's memory: goals, decisions, plans, measurements, and how everything works. It was written to be the source of notes for both humans and AI agents.

---

## 1. Goal & vision

- **One Go server platform, many games.** Games are modules that plug into a small contract (`Room`), not forks of the server.
- **Authoritative server.** Clients send intents (e.g. desired heading); the server simulates everything and is the only source of truth. Cheating-resistant by construction.
- **100k concurrent users** as the design target. Scale horizontally by sharding rooms across nodes when single nodes fill (see §7 for measured single-node capacity).
- **AI-heavy game production.** Games will be stamped out fast, largely by AI coding agents. That drives the architecture: every game has the identical, boring, repetitive shape (`games/<name>/` implementing the same 4-method contract), so agents copy a template instead of inventing structure.
- **Future platform features** — auth, persistence, chat, matchmaking — must be accommodatable without rewrites. Each has a planned lazy path (§8).
- **Stack principles** (enforced everywhere, see AGENTS.md): stdlib/native first, fewest dependencies, no speculative abstractions, deliberate shortcuts marked with `ponytail:` comments naming the ceiling and upgrade path.

## 2. Current state (v0, shipped)

- [x] Go server: WebSocket accept loop, per-conn reader/writer goroutines, ping keepalive, slow-client drop.
- [x] Room actor loop (`server/room.go`) — the reusable platform contract.
- [x] Game #1: **slither.io clone** (`games/slither/`) with headless tests.
- [x] Web client: TypeScript + Vite + PixiJS, protobuf over WS, interpolated rendering, death/respawn UI.
- [x] Load test tool (`loadtest/`) + measured scaling numbers (§7).
- [x] Server serves the built client from one origin (`web/dist`), vite dev proxy for hot reload.
- [ ] Game #2 (agar.io clone) — proves the contract generalizes before AI starts stamping games.
- [ ] Auth, persistence, chat, matchmaking, multi-node — deliberately not built yet (§8).

## 3. User manual

### Play

```bash
go run ./server        # from repo root, listens on :8080
```

Open http://localhost:8080 in **two tabs** (you need a second player to test kills).

| control | action |
|---|---|
| mouse | steer (snake turns toward cursor, turn rate is server-clamped) |
| hold left click / Space | boost (burns length, requires length > 22) |
| die (hit a body or the wall) | click anywhere to respawn |

Eat pellets to grow. Your head kills you if it touches any other snake's body — bodies don't die, only heads do. Dead snakes burst into pellets.

### Develop

```bash
# full check
go vet ./... && go test ./...
cd web && npm run check && npm run build && cd ..

# hot-reload client dev loop
go run ./server                 # terminal 1
cd web && npm run dev           # terminal 2 — vite :5173, proxies /ws to :8080
```

### Proto changes

Edit `proto/game.proto`, regenerate (output is committed so builds don't need protoc):

```bash
PATH="$PATH:$(go env GOPATH)/bin" protoc --go_out=. --go_opt=module=gameempire proto/game.proto
```

The web client parses the .proto file at runtime — no JS codegen step.

### Load test

```bash
go run ./server                       # terminal 1
go run ./loadtest -n 500 -dur 15s     # terminal 2 (raise ulimit -n for >500 bots)
```

## 4. Architecture

```
GameEmpire/
  proto/game.proto            # single wire schema shared by server + client
  proto/game.pb.go            # generated (committed)
  server/main.go              # /ws upgrade, per-conn reader+writer, ids, Welcome, static serving
  server/room.go              # Room contract + runRoom actor loop   <-- the platform
  games/slither/slither.go    # game #1: pure sim, zero I/O
  games/slither/slither_test.go
  loadtest/main.go            # bot swarm + latency measurement
  web/                        # TS + Vite + PixiJS client (src/net.ts, render.ts, main.ts)
```

### The actor model, lazily

There is no actor framework. **A goroutine with channels is the actor.** The server runs one room goroutine that owns all game state; connection goroutines feed it events (`join`/`message`/`leave`); a ticker drives `Tick`. Games therefore contain **zero locks and zero I/O** — single-threaded by construction, which also makes sims deterministic and headless-testable. protoactor-go (or similar) becomes interesting only when rooms span nodes.

### Wire protocol

WebSocket binary frames: `[1-byte message type][protobuf payload]`.

| byte | message | direction |
|---|---|---|
| 0x01 | Join{name} | C→S |
| 0x02 | Input{angle, boost} | C→S |
| 0x81 | Welcome{id} | S→C |
| 0x82 | Snapshot{me, snakes[], food[]} | S→C |

Snapshots are sent every 100ms (10Hz), filtered to each player's viewport (radius 1400 units). Points are int-snapped `sint32`. The client renders ~100ms in the past and lerps between the last two snapshots (heads only — path points need no interpolation).

### Slither sim design (the interesting bit)

- A snake's body is **path history, not segments with physics**: the head moves (speed 170, boost 340 units/s; turn rate clamped to 4.2 rad/s), and a point is committed every 8 units traveled. The last N points ARE the body. This is one struct and a loop instead of a segment solver.
- Input is just a heading request; the server clamps the turn — that clamp is the entire skill mechanic of slither.
- Death: head vs other snakes' points (radius 20) or the world border. Dead bodies convert to pellets. Collision passes snapshot deadness at pass start so head-on collisions kill both.
- Food: 900 pellets maintained; eaten pellets grow mass (+1 point), world tops back up.

## 5. Stack decisions & rationale

| choice | rationale | rejected alternative |
|---|---|---|
| custom Go server | full control of tick loop, AOI, netcode | **Nakama** (open-source Go game server with auth/chat/matchmaking built in) — great ship-fast option, but its match handler model eventually fights tight netcode needs. Revisit if platform maintenance outweighs control. |
| gorilla/websocket | boring, fast enough to ~100k conns/node | nbio/gnet event-loop — swap in only if the WS layer shows in profiles |
| goroutine-per-room (no framework) | Go's native actor model; zero deps | protoactor-go — add when rooms span nodes |
| protobuf, hand-framed | compact, both-sides codegen-free on JS side | JSON (bandwidth), gRPC (wrong shape for game loops) |
| PixiJS (2D) + Three.js (3D, later) | fastest widely-used engines, and the largest AI training surface — agents generate Pixi/Three code well | Phaser, Babylon, custom canvas |
| TypeScript + Vite | one language across all games, instant HMR | per-game stacks (fragmented AI surface) |
| compile-in game packages | no plugin loader to build/debug | plugin systems, dynamic loading — YAGNI until games come from outside the repo |
| full snapshots @10Hz | simplest correct thing; measured ceiling known (§7) | delta compression — first optimization when needed |

### Netcode patterns per genre (patterns, not stack — AI can't skip these)

- **.io games (agar, slither)**: server snapshots + client interpolation. Works up to ~20Hz comfortably on WS.
- **3D shooters (future)**: client sends inputs @20-30Hz, server-authoritative with **client-side prediction + server reconciliation + lag compensation** (ring buffer of positions, analytic ray-vs-capsule hit tests). No server-side physics engine — analytic hit tests are what fast shooters do anyway.

## 6. Roadmap / build order

1. ~~Game #1 end-to-end (slither — hardest AOI problem, simplest gameplay)~~ ✅
2. Extract a game template dir from slither.
3. **Game #2: agar.io clone** — stamps against the template, proves the Room contract generalizes. (Agar was originally #1; slither was chosen instead to test the contract harder with path-history bodies. Agar remains the designated second game: big-world cell sharding is its new problem.)
4. Let AI generate game #3+ from the template; humans review.
5. Platform features, each added only when its ceiling is hit (§8): JWT reconnect → Postgres persistence → chat → matchmaking → multi-node sharding → 3D shooter netcode.

## 7. Performance findings (measured)

Load test: N bots join, wander with realistic 12.5Hz inputs; each received snapshot measured as `local receive time − server timestamp`. Localhost, so server and bot swarm share one machine — absolute numbers are pessimistic, scaling shape is valid.

| bots | frames/s (target = 10×N) | p50 | p95 | p99 | max | server CPU | server RSS |
|---|---|---|---|---|---|---|---|
| 100 | 1,007 | 6.2ms | 12.4ms | 14.8ms | 18.7ms | 24% | 26MB |
| 500 | 4,998 | 29.8ms | 62.0ms | 80.4ms | 128ms | 131% | 48MB |
| 1000 | 6,554 | 52.8ms | 119.9ms | 165.8ms | 248ms | 199% | 74MB |
| 2000 | 7,317 | 67.2ms | 143.9ms | 184.7ms | 287ms | ~200% (pegged, 2 cores) | 125MB |

**Interpretation:**
- ≤100 players/world: excellent. 500: playable (p95 well under the 100ms tick budget). 1000+: tick overruns begin (frames/s falls below 10×N), CPU saturates.
- Bottleneck order: (1) per-player full-snapshot marshal+send — ~135MB/s at 2k bots; (2) O(N×900) food viewport scan per tick; (3) protobuf allocation churn → GC.
- Extrapolation to 100k CCU: sharding alone needs ~50-100 nodes as-is; adding delta compression + food spatial hash + buffer reuse (~2-5k players/world) brings it to ~20-40 nodes. Real-world wire latency adds ~20-50ms on top of these localhost numbers.

## 8. Known ceilings & planned upgrades (the `ponytail:` ledger)

Every deliberate shortcut is marked in code with `ponytail: <ceiling>; <upgrade path>`. Do not fix one without a measurement.

| shortcut | ceiling | upgrade path |
|---|---|---|
| full snapshots, no deltas | bandwidth at ~1k players/world | delta compression vs last-acked snapshot |
| brute-force food/eat scan O(N×food) | ~100 players/world CPU | spatial hash grid |
| brute-force snake collisions O(n²×path) | ~100 snakes/world | segment spatial hash |
| viewport filter on heads only | long tails pop in at viewport edge | bbox overlap test |
| one global room per process | one world per process | room registry (`map[string]Room`) + per-game rooms, then shard worlds into cell actors |
| one global tick rate (100ms) | games needing other rates | tick rate in room registry entry |
| anonymous ids, no auth/reconnect | tab refresh loses your snake | JWT reconnect token + Redis room→node lookup |
| no persistence | scores lost on restart | Postgres + pgx; Redis for presence |
| no chat / matchmaking | — | chat IS rooms (reuse the Room primitive); matchmaking = Redis sorted set |
| drop slow clients (64-frame out queue) | slow-but-recoverable connections die | per-player rate shaping |
| fixed-rate input send (12.5Hz) | wasted bandwidth | send-on-change |
| single machine benchmarks | numbers include same-host contention | multi-host load test rig |

## 9. Decision & bug log

- **Nakama evaluated, custom build chosen** — netcode control (§5).
- **agario deferred, slither first** — user pick; slither's path-history bodies stress the contract harder. Agar's world-cell-sharding becomes the lesson of game #2.
- **Fixed: invisible own snake** — server excluded your snake from your own snapshot; the client renders only from `snakes[]`, so you saw only the *other* tab's snake (which ignored your mouse). Fix: include self.
- **Fixed: head-on collisions killed only one snake** — newly-dead bodies went intangible mid-pass. Fix: snapshot deadness at pass start (`wasDead`).
- **Build fix: top-level await** in client main — wrapped in async IIFE (vite's default targets lack TLA).
- **Loadtest lesson: reader bailed on Welcome frames** — non-snapshot messages must be skipped, not treated as errors.

## 10. Agent instructions

See `AGENTS.md` (commands, invariants, conventions, known traps). Original implementation plan snapshot: `~/.local/share/opencode/plans/gameempire-slither-v0.md`.
