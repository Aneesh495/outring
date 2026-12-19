# Outring preview 1

Playable local or private-LAN 3D battle royale. The archive embeds the browser client and comes with the simulation, server and replay verifier. Build targets are Linux amd64 and macOS arm64.

Unpack your platform archive, run `./outring serve` and open [127.0.0.1:8080](http://127.0.0.1:8080). Choose solo, duo, trio or squad and fill the remaining slots with bots. Two or more clients can join through an invite on a trusted LAN.

`evidence.tar.gz` contains four group-size replays, the 64-participant load, the dense finale, a two-browser match and reconnect transcript, regional and bot measurements, and the results of the rehashed negative controls. `SHA256SUMS` covers both binary archives and the evidence archive.

This is a prerelease. The [acceptance record](https://github.com/Aneesh495/outring/blob/v0.1.0-preview.1/docs/acceptance.md) lists open gates, including a real 64-client networking soak, live authority rollback, the wider platform and controller matrix, and a larger balance campaign.
