# AGENTS.md — conventions for AI agents working on GameEmpire

## Commands

```bash
# server
go vet ./... && go test ./...        # run before declaring done
go run ./server                      # serve on :8080 (NOT `go run .` — main is in server/)

# regenerate protobuf after editing proto/game.proto (generated file is committed)
PATH="$PATH:$(go env GOPATH)/bin" protoc --go_out=. --go_opt=module=gameempire proto/game.proto

# web client (in web/)
npm install && npm run check && npm run build   # check = tsc --noEmit

# load test (server must be running)
go run ./loadtest -n 500 -dur 15s
ulimit -n 10000                      # raise before >500 bots on macOS

# dev loop: `go run ./server` in one terminal, `npm run dev` in web/ (vite :5173 proxies /ws)
```

## Architecture invariants

- **Room contract** (`server/room.go`): every game implements `Room` (Join/Leave/Handle/Tick). ALL methods run on one goroutine (the room actor loop) — games must not take locks, start goroutines, or do I/O in the sim.
- **Games are pure Go packages** under `games/<name>/`, zero I/O, deterministic, headless-testable. No plugin system — compile-in. Structural typing means games must NOT import `server` (avoids cycle).
- **Wire format**: WebSocket binary, `[1-byte msg type][protobuf bytes]`. Type constants live in `games/slither` (MsgInput=2, MsgSnapshot=0x82) and `server/main.go` (msgJoin=1, msgWelcome=0x81). When adding a message type, update BOTH the Go consts and `web/src/net.ts` MSG map.
- **Client consumes the raw .proto** at runtime (`?raw` import + protobufjs parse). No pbjs codegen step.
- Run server from repo root — it serves `web/dist` relative to cwd.

## Conventions

- **`ponytail:` comments mark deliberate ceilings** — a known limitation plus its upgrade path. Do not "fix" one without a measurement showing it matters. Do not delete them.
- Minimal deps: server = gorilla/websocket + protobuf only. Client = pixi.js + protobufjs + vite + typescript. Adding a dependency requires a better reason than "it's convenient".
- Every non-trivial sim behavior gets a headless test in `games/<name>/` (see `slither_test.go` for the pattern: inject snakes, call `g.step(dt)`, assert).
- Fixed timestep sims: all logic inside `step(dt)`; `Tick(now)` just derives dt and calls snapshot.
- Tests must be deterministic — random food placement must not affect assertions (check outcomes that are position-independent, or overwrite `g.food`).

## Known traps (already bitten)

- `go run .` from root fails — main package is `server/`.
- Snapshots must include the player's OWN snake in `snakes[]` (client renders only from that list; `me` is for camera/alive only).
- Collision passes must snapshot deadness at pass start (`wasDead` set) or head-on kills only register one death.
- Loadtest reader must `continue` on non-snapshot frames (Welcome arrives first).
- `time.Duration` flags need units: `-dur 15s` not `-dur 15`.
