# Torrents

rTorrent downloads and seeds. Flood is its web interface, at
`https://flood.den.mklv.tech`. Both run in the [vpn pod](vpn.md), so all their
traffic goes through AirVPN.

## Why rTorrent

rTorrent replaced qBittorrent. It can seed thousands of torrents with little
memory. The image is our own build of the upstream project, from the
`dmikalova/rtorrent` repo, because upstream has no image.

## Add a torrent

1. Log in to Flood with `FLOOD_USERNAME` and `FLOOD_PASSWORD` from
   `secrets/den.sops.json` in the infrastructure repo.
2. Add a `.torrent` file or a URL. Keep the destination `/downloads/complete`.

| Path in Flood           | Path on den                  | Contents                      |
| ----------------------- | ---------------------------- | ----------------------------- |
| `/downloads/complete`   | `~/data/rtorrent/complete`   | complete torrents, which seed |
| `/downloads/incomplete` | `~/data/rtorrent/incomplete` | torrents that still download  |
| (none)                  | `~/data/rtorrent/session`    | the `.torrent` files          |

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

Use the `.torrent` file, not a magnet link, for a private tracker. A magnet
link does not show the private flag until rTorrent has the metadata, so
rTorrent can use DHT before that.

## Configuration

`mgmt/user/files/rtorrent/rtorrent.rc` is the whole configuration. The
container mounts it read-only. A setting that you change in Flood for
rTorrent is lost at the next restart. Change the file, then bump `vpn-pod` in
`mgmt/user/main.mcl`.

- DHT and PEX are on for public torrents. Private trackers forbid them.
  rTorrent uses neither for a torrent with the private flag, which private
  trackers set in their `.torrent` files.
- The port is the AirVPN forwarded port, from `RT_PORT`.
- The RPC of rTorrent can run shell commands. It is a unix socket in
  `/srv/cache/rtorrent/rpc`, and only rTorrent and Flood mount it. Do not open
  a TCP port for it. The containers of the pod share one network.
- rTorrent needs shared mmap, which mergerfs refuses if `cache.files` is
  `off`. A Go test and `den check` look for this.

The names of the settings changed in rTorrent 0.16. Many guides show the old
names. Some old names still load and have no effect, so read the value back
through the RPC after a change.

## Stop seeding: the `no-seed` tag

A torrent with the Flood tag `no-seed` stops when it is complete. The data is
already in `/downloads/complete` by then, so the torrent is done: it keeps its
files, uploads nothing, and stays in the list as stopped.

- Add the tag in Flood, when you add the torrent or later.
- A torrent that already seeds stops within a minute of the tag.
- Remove the tag, then start the torrent, to seed it again. While the tag is
  on, a torrent that you start by hand stops again within a minute.

Flood keeps its tags in `d.custom1`, a comma separated list. `rtorrent.rc`
matches `no-seed` as a whole tag, so `no-seed-later` does not match.

rTorrent can also stop at a ratio or a time, with no tag. den sets none of
these, because most torrents here seed for the trackers. For a global rule,
`ratio.min.set` (in percent, so 200 is 2.0), `ratio.max.set`,
`ratio.upload.set` and `group.seeding.ratio.command = d.stop=` stop a torrent
at a ratio, and a `schedule` that reads `d.timestamp.finished` stops it after
a time.

## Theme

The light mode of Flood uses the Monokai Pro Light colors. The dark mode keeps
the colors of Flood. Use the button at the bottom of the sidebar to change the
mode.

Flood has no setting for a custom style, and its page is embedded in its server
file. At each start, `den-flood-theme` takes that file from the Flood image,
adds `mgmt/user/files/flood/monokai-pro-light.css` to the page, and writes the
result to `/srv/cache/flood/index.js`. The container mounts that file.

A new version of Flood can add parts that the theme does not have. These parts
keep the colors of Flood. If `den-flood-theme` does not find the page, Flood
starts with its own colors, and the journal of `flood.service` has a message.

After a change to the theme, bump `flood` in `mgmt/user/main.mcl`.

## State

| Data                                 | Path on den                     | Kopia |
| ------------------------------------ | ------------------------------- | ----- |
| The `.torrent` files and resume data | `/mnt/storage/rtorrent/session` | yes   |
| The Flood account and settings       | `/srv/appdata/flood`            | yes   |
| The RPC socket                       | `/srv/cache/rtorrent/rpc`       | no    |

rTorrent saves the session every 20 minutes, when a torrent is complete, and
at a stop.

## Disk load

The partial files are on the array, not on the NVMe. rTorrent has no write
cache of its own, but Linux keeps the new data in RAM for about 30 seconds and
then writes it in order. In a test in December 2026, a 555 MB download made
about 700 writes to one drive, and the file had 3 extents.

A large torrent that downloads slowly can make more small writes. To look for
this, run `filefrag` on the file in `/mnt/diskN/data`. If this becomes a
problem, put `incomplete` on the NVMe. The move to `complete` is then a copy,
which must not block rTorrent.

## Private trackers

Before you add the first torrent from RED or OPS, make sure that rTorrent
0.16.32 is on the client allowlist of the tracker. Do this again before each
bump of the rTorrent image. Only members can read the lists.

## Change the Flood login

`den-app-login` makes the Flood account at the first start. It cannot change
an account that exists.

1. Change `FLOOD_USERNAME` or `FLOOD_PASSWORD` in `secrets/den.sops.json` in the infrastructure
   repo, and push.
2. Write the new values on den:

   ```sh
   ssh den sudo systemctl restart den-secrets.service den-user-env.service
   ```

3. Delete the account. This does not touch the torrents:

   ```sh
   ssh den 'systemctl --user stop flood && rm -r /srv/appdata/flood/db && systemctl --user start flood'
   ```
