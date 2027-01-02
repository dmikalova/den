# Jellyfin

Jellyfin streams movies and TV episodes from den to a phone or a browser. It
is at `https://jellyfin.den.mklv.tech`, on the tailnet only. The quadlet is
`mgmt/user/files/containers/systemd/jellyfin.container`.

## Connect a phone

1. Install Tailscale, and log in to the tailnet.
2. Install the Jellyfin app.
3. Add the server `https://jellyfin.den.mklv.tech`.
4. Log in with `JELLYFIN_USERNAME` and `JELLYFIN_PASSWORD` from
   `secrets/den.sops.json` in the infrastructure repo.

Tailscale connects the phone to den directly, if the network permits it. If
not, the video goes through a Tailscale relay, which is slow. To see which one
it is, run `tailscale ping <phone>` on den. `via DERP` is a relay.

## The library

The home page shows `Collections` first. Each collection is a franchise. It has
the movies and the show seasons of the franchise together, in order of release.
A season opens to its episodes. `All Videos` is the flat list of all titles, and
gives the home page its row of new videos. To hide it, go to the home settings
of the user.

`den library` does this. `den-library.timer` starts it every 5 minutes.

1. It reads the names of the files in `~/data/rtorrent/complete`.
2. It makes a folder for each movie and each show in
   `/srv/cache/jellyfin-library/videos`. The folders have links to the
   downloads. The downloads do not move, so rTorrent continues to seed them.
3. If a download changed, it starts a scan in Jellyfin and puts each title in
   its franchise.

Jellyfin puts a movie with the other movies of its TMDB collection. A title with
no franchise gets a collection of its own.

### Add a franchise

TMDB does not group shows, and it does not have all short films. For these, add
a line to `mgmt/user/files/jellyfin/franchises.txt`:

```text
Blade Runner: Blade Runner, 2036 Nexus Dawn, 2048 Nowhere to Run
```

The name of the franchise comes first. Then put the start of each title. Push
the change, and den does the rest. If you rename a franchise, delete the old
collection in Jellyfin.

### Correct a title

If `den library` does not find a title on TMDB, it writes `no metadata for` and
the title to the journal of `den-library.service`. Use `Identify` in the menu of
the title in Jellyfin.

## Video conversion

The phone plays most files as they are. If it cannot, or if the connection is
slow, Jellyfin converts the video on the GPU. ComfyUI and llama-swap use the
same card, so a conversion can fail if they fill its memory.

## Isolation

If a person breaks into Jellyfin, these limits apply:

| Limit                                         | Where                            |
| --------------------------------------------- | -------------------------------- |
| The media and the image are read-only         | `jellyfin.container`             |
| No capabilities                               | `container.d/10-hardening.conf`  |
| Root in the container has no account on den   | `UIDMap` in `jellyfin.container` |
| No connections to den, the LAN or the tailnet | `den-container-egress`           |

Jellyfin can still connect to the internet on ports 80 and 443, because it
downloads posters there. The network is open for a moment at each start, before
the rules load.

Jellyfin does not own the media, so each file must be world-readable. The umask
of rTorrent does this.

The files in `/srv/appdata/jellyfin` and `/srv/cache/jellyfin` belong to ID
149999 on den. Podman sets the owner at the start. To change a file by hand, use
`podman unshare`.

## Update the image

Renovate opens a pull request 3 days after a Jellyfin release. Read the release
notes, and merge the pull request. The `jellyfin-image` step in
`mgmt/user/main.mcl` then restarts Jellyfin on the new image.

An update can change the database, and an older version cannot read it then. To
go back, restore `/srv/appdata/jellyfin` from a backup.

## The login

`den-app-login` makes the account, the library and the GPU settings at the
first start. At each start, it sets the libraries to keep subtitles in `/config`,
because the media is read-only. It cannot change an account that exists.

1. Change `JELLYFIN_USERNAME` or `JELLYFIN_PASSWORD` in
   `secrets/den.sops.json` in the infrastructure repo, and push.
2. Make the same change in Jellyfin, in the user settings.
3. Write the new values on den:

   ```sh
   ssh den sudo systemctl restart den-secrets.service den-user-env.service
   ```

## State

| Data                               | Path on den                   | Kopia |
| ---------------------------------- | ----------------------------- | ----- |
| The account, library and settings  | `/srv/appdata/jellyfin`       | yes   |
| The images and the converted video | `/srv/cache/jellyfin`         | no    |
| The links to the downloads         | `/srv/cache/jellyfin-library` | no    |

## Do not make it public

Jellyfin had security problems that need no login. Its developers fix the
newest version only. Keep it on the tailnet, and merge each update.
