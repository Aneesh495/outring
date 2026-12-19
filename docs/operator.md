# Operating a private match

## Listen and recover

- Default bind is `127.0.0.1:8080`. To host on a trusted network, run `outring serve -bind 0.0.0.0:8080 -data run/matches` and give guests the host's LAN address and invite code.
- The data directory contains an Ed25519 release-of-seed signing key and completed match receipts. Use a persistent, writable directory. Preserve `signing.key` privately across server restarts. The key is never included in a replay or release.
- Match sessions live in process memory. After a process restart, create a new room. The server verifies fully staged terminal archives against its signing key and publishes them to the data directory. Invalid stages and name conflicts remain available for inspection. Verify a completed match with `outring verify path/to/match.replay.json`.
- A browser reload retains the session token in that tab. Closing the tab normally discards it. Reconnect before the grace period ends to continue playing. An eliminated player can reload and return to a permitted spectator view.
- If replay status is failed, inspect the server log and check storage and permissions. Recovery requires a complete `.pending.replay.json` file written before the interruption. Move verified completed receipts out of the archive directory when it reaches its bounded count or storage capacity.
- Assets are compiled into the binary. A missing asset request returns 404. If a browser cannot initialize WebGL 2, check hardware acceleration or use a desktop browser with a working WebGL 2 context.
- To verify a distributed replay against a known server, provide its trusted public key in hexadecimal and the expected source SHA to `outring verify -signer PUBLIC_KEY -source SHA capture.json`.

## Terrain authoring

[Biome names and landmarks](../internal/game/world.go) define the world atlas. The four terrain profiles share boundary vertices. Tune surface parameters, reusable prop density, cache tables and landmark placement together. The desktop client reads chunk geometry directly from the server. `outring map -seed 172403` prints the biome atlas and cache population. Run the seam and traversal tests after a terrain edit. Run the full campaign after changing cover or cache density because both change match behavior. The preview's terrain authoring workflow uses source parameters and command-line inspection.
