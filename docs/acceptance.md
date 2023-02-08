# Preview acceptance

The GitHub Release includes the campaign JSON and complete replays. Use the release's `SHA256SUMS` to verify the downloaded assets. Verify individual replays with the matching binary, expected source SHA and the `verify` command.

| Gate | Preview evidence | Open coverage |
| --- | --- | --- |
| G01 | Solo, duo, trio and squad bot matches complete over all four biomes. The LAN test and two-browser transcript cover human drop, server-acknowledged movement, reconnect and recap. The pilot checks the decisive revive and team result. | Large multi-human playtest across every mode. |
| G02 | The scripted 64-player fixture gathers participants in the final circle and samples partitioned snapshots and a full-broadcast baseline on identical ticks. Exported byte counts are JSON payloads. | Real 64-client soak, network impairment campaign and measured browser correction tails. Four-tick stale position distance estimates possible discrepancy. |
| G03 | 100,000 isolated ownership/presence steps, five semantic controls, and a natural-input four-player finale. The provenance test rejects a source mismatch. | Live rollback/reconciliation after authority process failure and broad randomized network scheduling. |
| G04 | Chunk seam and traversal tests, missing static asset path, restart identity, completed replay verification and a two-client archive download. | Packaged browser runs across a full platform matrix and interrupted archive recovery. |
| G05 | Round-trip regional loot and exposure counters and eight paired fixed-seed direct/adaptive comparisons. | Large, blinded balance campaign and human fairness validation. |
| G06 | Linux amd64 and macOS arm64 executable archives embed the 3D browser client, private-room server and verification commands. | Native browser build, physical controller matrix and 60+ FPS hardware verification. |

Preview 2 adds a portable coordinate regression for a Linux replay witness that differed by one rounding step on macOS arm64 in preview 1. It keeps exact verification for events, final state and spectator observations.

Stable remains gated on the open coverage above, room and map authoring polish, production animation assets, and the flagship delivery thresholds in the build brief. The low graphics profile targets 30 frames per second; Auto follows display cadence near 60 where the device permits it, and High uses a higher render scale and uncapped pacing. Headless software-rendering results establish functional render coverage. They do not establish a hardware target.

Minimum real-client transcript uses an independent host browser context and guest browser context. Host creates a duo room, guest joins using the invite, host fills two remaining slots with bots, both deploy, a movement command advances host position, guest goes offline and returns with the same seat, and the host downloads and verifies the match receipt.

[The browser harness](../tools/browser-smoke.mjs) is run by GitHub Actions against the unpacked executable. To repeat it, install `playwright-core@1.58.2` into a temporary prefix and point `PLAYWRIGHT_ENTRY` to its `index.mjs`. Set `CHROME_BIN` to your Chrome executable, start Outring, and run `node tools/browser-smoke.mjs`. Provide `OUTRING_URL` when using a nonstandard port. Add `OUTRING_SCREENSHOTS=1` to capture the lobby, island and recap.
