# Architecture and decisions

![Authoritative match data flow](diagrams/01-authority.svg)

## Contracts

All match time is server tick time at 20 Hz. World units and yaw radians are explicit in `internal/game/types.go`. The checked-in map seed determines public terrain and cache placement. A distinct storm seed stays server-side until it appears in a completed replay. The join response supplies a random bearer token bound to the room and player seat. Figural data flows through JSON. The server caps input length, slot count, active room count, nearby actors, loot and recent events.

## Decision records

### 01 · Simulation owner

A native Go loop owns motion, presence, item transfers and terminal state. Running rules separately in the browser would make pickup contention difficult to settle. Browser interpolation is display state. [Authority diagram](diagrams/01-authority.svg)

### 02 · Tick ordering

Presence changes apply before input. The largest fresh sequence wins within the tick for each player. Motion precedes interactions. Damage applies after interaction collection, then the director settles all teams once. Stable seat ordering makes equal-tick item claims reproducible. [Tick diagram](diagrams/02-tick.svg)

### 03 · Inventory identity

A cache item keeps a stable numeric ID across pickup, release and repickup. Ownership and consumption live on that record. A player's pack is a bounded inverse index. The event ledger checks both sides and rejects duplicate ownership even after a digest is recomputed. [Inventory diagram](diagrams/03-inventory.svg)

### 04 · Storm commitment

The server signs a digest of canonical config and storm seed with Ed25519. Clients get the signature and announced circles during play. Completed replays disclose the seed. For external trust, pin the operator public key through `verify -signer`. A self-contained replay establishes consistency with its embedded key. [Storm diagram](diagrams/04-storm.svg)

### 05 · Terrain chunks

The 512-unit island has 256 chunks, with shared surface vertices along the seams. Native movement and WebGL rendering use the same triangle interpolation. Players receive a five-by-five authorized terrain area and the browser releases old buffers. Stable world data stays independent of hidden actor state. [Terrain diagram](diagrams/05-terrain.svg)

### 06 · Visibility

A fixed-size cell index narrows the fields the authority must project. Team members appear within range. Rivals also require a terrain and cover visibility check. A downed player keeps their local view. An eliminated player can request a connected teammate's view. An eliminated team receives summary counters. [Visibility diagram](diagrams/06-visibility.svg)

### 07 · Transport

Small JSON requests and bounded projections keep the packaged LAN path dependency-free. Input is acknowledged with sequence numbers. The client interpolates snapshots and applies a small visual forward estimate. Under loss or high latency, ordered HTTP creates head-of-line delay. A UDP protocol would need an explicit new latency and loss campaign. [Transport diagram](diagrams/07-transport.svg)

### 08 · Recovery

A five-second heartbeat gap marks a human disconnected. A 16-second simulation grace period precedes elimination. Rejoining requires the same room token. Process restart invalidates in-progress rooms. The server writes terminal captures to a durable stage before linking them to the final archive name. Startup verifies and promotes complete stages while preserving conflicts and invalid evidence. [Recovery diagram](diagrams/08-recovery.svg)

### 09 · Bots

Direct and adaptive policies receive bounded, line-of-sight rival observations. The adaptive policy rotates into the announced ring earlier, prioritizes gear and nearby rescues, and selects a coarse cell before local obstacle avoidance. Both submit the same command shape as a human. [Bot diagram](diagrams/09-bots.svg)

### 10 · Replay

The capture includes roster, ordered accepted inputs, observed events, selected projections, terminal state and source. The verifier checks the signed seed, folds an independent event ledger, then reruns the authoritative rules. A recorded event that passes the outer digest still has to agree with the other witnesses. [Replay diagram](diagrams/10-replay.svg)

### 11 · Browser

Shaders and authored geometric primitives keep terrain and gear available offline. Render quality changes raster scale and pacing. It does not affect authoritative controls. The controller code uses the browser's gamepad implementation. Its measured coverage is listed in the acceptance record. [Rendering diagram](diagrams/11-rendering.svg)

### 12 · Release

A manual GitHub Actions workflow accepts a version tag on its own source commit, tests and archives Linux and macOS binaries, verifies an unpacked Linux binary, then publishes a checksummed prerelease. A stable release depends on the remaining acceptance gates. [Release diagram](diagrams/12-release.svg)
