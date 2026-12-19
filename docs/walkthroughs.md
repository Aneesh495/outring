# Source walkthroughs

## Trace a pickup

Start with two browser inputs hitting `POST /api/rooms/{code}/input` in [the HTTP handler](../internal/lobby/http.go). The handler binds the command seat to its token, rejects a stale sequence and stores one pending command per seat. [The room ticker](../internal/lobby/lobby.go) drains pending messages and [the match](../internal/game/match.go) advances movement and collects interactions. The first eligible seat claims the item. The second sees a current owner. The [ledger](../internal/evidence/oracle.go) subsequently checks that there is one owner and one final pack entry.

## Follow a storm phase

[Schedule](../internal/game/storm.go) uses a separate seed to choose nested centers and binds the full config to the commitment. `At` returns the current circle and the next phase only after its announcement. [Projection](../internal/game/view.go) exposes this bounded value and the public commitment. The [client](../internal/lobby/web/app.js) shows the current and announced ring on the minimap. Review the signed reveal with `outring verify` after export.

## Rejoin a private match

[Room membership](../internal/lobby/lobby.go) uses a random token and timestamps. The browser stores the token in its tab's session storage. [A reload](../internal/lobby/web/app.js) recovers the room and the latest acknowledged input sequence. A gap first yields a disconnect event, then a reconnect event if the seat returns within the server's grace period. The validation campaign also checks the terminal archive is missing before a match has completed.

## Check the last circle

Run `./bin/outring acceptance -out run/evidence` and inspect `run/evidence/campaign.json`. The [finale pilot](../internal/evidence/finale.go) steers all four clients from the carrier. At the contested tick, two clients request one item, a teammate's revive completes and a different client disconnects. [Replay verification](../internal/evidence/replay.go) regenerates the decisive state and checks the recorded teammate-only spectator view. The [negative controls](../internal/evidence/campaign.go) recompute the ordinary digest after changing the evidence and still require rejection.
