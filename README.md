# Outring

Outring is an original 3D island battle royale for solo practice or a private LAN. Glide from a carrier, open contested caches, rescue downed teammates and stay inside a shrinking storm. The Go server owns the match. The browser renders terrain and accepts player input over HTTP.

## Run

Download the archive for your system from [GitHub Releases](https://github.com/Aneesh495/outring/releases). The preview packages target macOS arm64 and Linux amd64.

```sh
tar -xzf outring-darwin-arm64.tar.gz
cd outring-darwin-arm64
./outring serve
```

Open [127.0.0.1:8080](http://127.0.0.1:8080) in a desktop browser with WebGL 2. Pick a group size and slots, then select **Play with bots**. All files needed by the browser are served by the executable.

For a private LAN, start `./outring serve -bind 0.0.0.0:8080` on the host. Players open the host's LAN address in their browsers. The host selects **Host LAN** and shares the invite code. Once the crew has joined, the host deploys and remaining slots become bots. The shipped HTTP listener is for localhost and trusted LAN use.

Open **Match options** to choose a terrain seed or a bot policy before creating the room. Reuse a map seed to practice on the same terrain and caches.

| Action | Keyboard and mouse | Controller mappings |
| --- | --- | --- |
| Move and look | WASD and mouse, click to capture the cursor | Left and right sticks |
| Deploy | Space | A |
| Pulse | Left mouse button | RT |
| Pick up or revive | E, hold near a downed teammate to revive | X |
| Select and use gear | 1–4 then Q | Y then B |
| Drop selected item | X | LB |
| Ping your position | G | RB |
| Cycle teammate view | F | D-pad right |

A built-in short-range pulse is always available. Burst gear extends range and Arc gear covers a wider game-space angle. Mend restores energy, Guard charges your shield, and Skip moves you a short distance subject to cover. An equipped item stays equipped when you select a consumable. Field, refined and radiant gear differ in pulse strength. The recap links a signed-seed replay once the server has archived it.

## Build and verify

Go 1.25.6 is pinned in `go.mod`. The browser client and server have no third-party runtime packages or CDN calls.

```sh
make bootstrap test
./bin/outring map
./bin/outring demo -group 3 -size 12 -out run/trio.replay.json
./bin/outring verify run/trio.replay.json
./bin/outring acceptance -out run/evidence
./bin/outring verify run/evidence/dense-finale.replay.json
```

The acceptance command runs four team sizes, a frozen 64-participant final-circle load, a four-client contention scenario from the carrier, 64 counterbalanced bot matches, 100,000 isolated ownership and presence transitions, and five rehashed negative controls. A second verifier folds recorded events into final inventory and standings. The main verifier also replays original inputs and compares view witnesses, all events and the winner.

See [architecture and decisions](docs/architecture.md), [walkthroughs](docs/walkthroughs.md), [operator guide](docs/operator.md), [evidence and open gates](docs/acceptance.md) and [source and asset notices](NOTICE.md).
