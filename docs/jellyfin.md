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

The `Downloads` library is `~/data/rtorrent/complete`, read-only. rTorrent
moves a torrent there when it is complete, so Jellyfin does not show a partial
file. The library is mixed: it has movies and episodes. Jellyfin shows an
episode as a movie with the name of its file, because the files have no folder
for each series.

Jellyfin looks for new files when they arrive, and also at each scheduled
scan.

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
first start. At each start, it sets the library to keep subtitles in `/config`,
because the media is read-only. It cannot change an account that exists.

1. Change `JELLYFIN_USERNAME` or `JELLYFIN_PASSWORD` in
   `secrets/den.sops.json` in the infrastructure repo, and push.
2. Make the same change in Jellyfin, in the user settings.
3. Write the new values on den:

   ```sh
   ssh den sudo systemctl restart den-secrets.service den-user-env.service
   ```

## State

| Data                                | Path on den             | Kopia |
| ----------------------------------- | ----------------------- | ----- |
| The account, library and settings   | `/srv/appdata/jellyfin` | yes   |
| The images and the converted video  | `/srv/cache/jellyfin`   | no    |

## Do not make it public

Jellyfin had security problems that need no login. Its developers fix the
newest version only. Keep it on the tailnet, and merge each update.
