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

## The login

`den-app-login` makes the account, the library and the GPU settings at the
first start. It cannot change an account that exists.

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
