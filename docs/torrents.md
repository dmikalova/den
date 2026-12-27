# Torrents

rTorrent downloads and seeds. Flood is its web interface, at
`https://flood.den.mklv.tech`. Both run in the [vpn pod](vpn.md), so all their
traffic goes through AirVPN.

## Why rTorrent

rTorrent replaced qBittorrent. It can seed thousands of torrents with little
memory. The image is our own build of the upstream project, from the
`dmikalova/rtorrent` repo, because upstream has no image.

## Add a torrent

1. Log in to Flood as `dmikalova`. The password is `FLOOD_PASSWORD` in
   `secrets/den.sops.json` in the infrastructure repo.
2. Add a `.torrent` file or a URL. Keep the destination `/downloads/complete`.

| Path in Flood           | Path on den                  | Contents                      |
| ----------------------- | ---------------------------- | ----------------------------- |
| `/downloads/complete`   | `~/data/rtorrent/complete`   | complete torrents, which seed |
| `/downloads/incomplete` | `~/data/rtorrent/incomplete` | torrents that still download  |

rTorrent downloads to `incomplete`. When the torrent is complete, rTorrent
moves it to `complete` and continues to seed it. `~/data` is a link to
`/mnt/storage`.

- If you select a different destination, the torrent stays there from the
  start.
- If the data is in `complete` before you add the torrent, rTorrent checks the
  data and seeds it in place.
- If a different file with the same name is in `complete` when the download is
  complete, rTorrent does not move the torrent. It seeds from `incomplete`.
  Kopia and SnapRAID skip that directory.

A magnet link for a public torrent can fail, because DHT is off. Use the
`.torrent` file.

## Configuration

`mgmt/user/files/rtorrent/rtorrent.rc` is the whole configuration. The
container mounts it read-only. A setting that you change in Flood for
rTorrent is lost at the next restart. Change the file, then bump `vpn-pod` in
`mgmt/user/main.mcl`.

- DHT and PEX are off, because the private trackers forbid them.
- The port is the AirVPN forwarded port, from `RT_PORT`.
- The RPC of rTorrent can run shell commands. It is a unix socket in
  `/srv/cache/rtorrent/rpc`, and only rTorrent and Flood mount it. Do not open
  a TCP port for it. The containers of the pod share one network.
- rTorrent needs shared mmap, which mergerfs refuses if `cache.files` is
  `off`. A Go test and `den check` look for this.

The names of the settings changed in rTorrent 0.16. Many guides show the old
names. Some old names still load and have no effect, so read the value back
through the RPC after a change.

## State

| Data                             | Path on den                     | Kopia |
| -------------------------------- | ------------------------------- | ----- |
| The torrents and the resume data | `/srv/appdata/rtorrent/session` | yes   |
| The Flood account and settings   | `/srv/appdata/flood`            | yes   |
| The RPC socket                   | `/srv/cache/rtorrent/rpc`       | no    |

rTorrent saves the session every 20 minutes, when a torrent is complete, and
at a stop.

## Private trackers

Before you add the first torrent from RED or OPS, make sure that rTorrent
0.16.32 is on the client allowlist of the tracker. Do this again before each
bump of the rTorrent image. Only members can read the lists.

## Change the Flood password

`den-app-login` makes the Flood account at the first start. It cannot change
the password of an account that exists.

1. Change `FLOOD_PASSWORD` in `secrets/den.sops.json` in the infrastructure
   repo, and push.
2. Write the new value on den:

   ```sh
   ssh den sudo systemctl restart den-secrets.service den-user-env.service
   ```

3. Delete the account. This does not touch the torrents:

   ```sh
   ssh den 'systemctl --user stop flood && rm -r /srv/appdata/flood/db && systemctl --user start flood'
   ```
