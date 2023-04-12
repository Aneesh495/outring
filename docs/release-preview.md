# Outring preview 3

Playable local or private-LAN 3D battle royale. The archive embeds the browser client and comes with the simulation, server and replay verifier. Build targets are Linux amd64 and macOS arm64.

Preview 3 adds recoverable terminal archives, repeat play without consuming live slots for old recaps, map seed and bot policy controls, and standard gamepad coverage through the browser. Both packages include the operator guide, diagrams and linked source.

Unpack your platform archive, run `./outring serve` and open [127.0.0.1:8080](http://127.0.0.1:8080). Choose solo, duo, trio or squad and fill the remaining slots with bots. Two or more clients can join through an invite on a trusted LAN.

`evidence.tar.gz` contains complete replays and measurements for the frozen 64-player finale, both 64-client HTTP profiles, the browser controller and correction test, and the 64-match counterbalanced bot comparison. It also retains the group-size, ownership contention and semantic negative checks. `SHA256SUMS` covers both binary archives and the evidence archive.

This is a prerelease. The [acceptance record](https://github.com/Aneesh495/outring/blob/v0.1.0-preview.3/docs/acceptance.md) lists open gates, including a sustained multi-machine soak, active match recovery, physical controller coverage and human balance testing.
