# Preview acceptance

The GitHub Release includes the campaign JSON and complete replays. Use the release's `SHA256SUMS` to verify the downloaded assets. Verify individual replays with the matching binary, expected source SHA and the `verify` command.

| Gate | Preview evidence | Open coverage |
| --- | --- | --- |
| G01 | Solo, duo, trio and squad bot matches complete over all four biomes. The two-browser transcript covers human drop, server-acknowledged movement, reconnect, recap, and host selection of seed and bot tactics. The pilot checks the decisive revive and team result. | Large multi-human playtest across every mode. |
| G02 | The frozen finale gathers 64 players and samples partitioned snapshots and a full-broadcast baseline on identical ticks. Two separate 64-client HTTP sessions cover loopback and scripted delay/input loss. Chromium records horizontal target corrections under delayed view delivery. | Sustained multi-machine LAN and wide-area soak. Exported byte counts measure JSON payloads. |
| G03 | 100,000 ownership/presence steps, five semantic controls, a four-player finale and a timed disconnect/reconnect in each HTTP session. The provenance test rejects a source mismatch. | Restore active matches after authority failure, with live rollback and reconciliation. |
| G04 | Chunk seams, missing assets, restart identity, terminal archive recovery and completed replay verification. The archive crash-boundary test covers staged, already-linked, corrupt, differently signed and conflicting captures. | Broader packaged browser coverage. Process restart still clears active rooms. |
| G05 | Regional loot and exposure counters, eight prior fixed-seed comparisons and 64 counterbalanced head-to-head matches across four group sizes and two map seeds. | Blinded human fairness and balance validation. |
| G06 | Authenticated downloads for Linux amd64 and macOS arm64 bundle the client, server, source and operator docs. The browser test injects a standard Gamepad API device and checks acknowledged drop and movement. An Apple M2 rendered Auto and High at 60 FPS and Low at 30 FPS in the prior preview's short Metal sample. | Physical controller and browser matrix, plus refresh rates above 60 Hz. |

Preview 2 adds a portable coordinate regression for a Linux replay witness that differed by one rounding step on macOS arm64 in preview 1. It keeps exact verification for events, final state and spectator observations.

Stable remains gated on the open coverage above, room and map authoring polish, production animation assets, and the flagship delivery thresholds in the build brief. The low graphics profile targets 30 frames per second; Auto follows display cadence near 60 where the device permits it, and High uses a higher render scale and uncapped pacing. Headless software-rendering results establish functional render coverage. They do not establish a hardware target.

Minimum real-client transcript uses an independent host browser context and guest browser context. Host creates a duo room, guest joins using the invite, host fills two remaining slots with bots, both deploy, a movement command advances host position, guest goes offline and returns with the same seat, and the host downloads and verifies the match receipt.

[The browser harness](../tools/browser-smoke.mjs) is run by GitHub Actions against the unpacked executable. To repeat it, install `playwright-core@1.58.2` into a temporary prefix and point `PLAYWRIGHT_ENTRY` to its `index.mjs`. Set `CHROME_BIN` to your Chrome executable, start Outring, and run `node tools/browser-smoke.mjs`. Provide `OUTRING_URL` when using a nonstandard port. Add `OUTRING_SCREENSHOTS=1` to capture the lobby, island and recap.

The browser harness records the difference between the previous horizontal camera target and the next authoritative position in world units. It reports moving samples separately. During a short movement interval the harness delays delivery of received view responses in a repeating 25, 25, 25, and 130 ms pattern. The report retains raw samples and the number of delayed views. Add `OUTRING_CHROMIUM_RENDERER=metal` on a Mac to request the Metal backend.

## Repeat the HTTP load

Run the two profiles against a local preview server, one at a time.

```sh
OUTRING_LOAD_PROFILE=loopback node tools/network-smoke.mjs
OUTRING_LOAD_PROFILE=impaired node tools/network-smoke.mjs
./bin/outring verify run/network/network-impaired.replay.json
```

Both use 64 HTTP clients and pause one seat for 6.4 seconds. The impaired profile schedules 24 to 119 ms of delay before views and commands, and omits approximately one in eight eligible commands. HTTP RTT starts after the injected delay. Raw RTTs, actual skips, acknowledgements, terminal receipts and full replays ship alongside the summaries. Each room gets its own storm seed. Treat the observations as coverage for two workloads and retain the independent fixed-seed finale for controlled comparisons.

## Repeat the bot comparison

`outring acceptance` writes `balance.json` and a `balance/` replay for each match. Each of eight storm seeds gets two runs for each group size. The second run swaps adaptive and direct policies between odd and even teams on the same map and storm seed. The report lists every winner, draw, roster size and replay digest. These results describe the two bot policies' performance on the selected seeds.
