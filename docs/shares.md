# File shares

den exports the array over SMB. Samba is in the host layer, not a container,
because a container that bind mounts the whole array in order to re-export it
is a container in name only.

## Reach

Shares are on the tailnet and nowhere else. Two things make that true, and
either one alone would do:

- `ufw` denies inbound from the LAN except ssh and mDNS, and allows everything
  in on `tailscale0`.
- `smbd` has `hosts allow` set to loopback and the Tailscale ranges
  (`100.64.0.0/10`, `fd7a:115c:a1e0::/48`), and refuses every other peer.

`smbd` listens on all addresses. It cannot use `bind interfaces only`, because
Samba does not bind an interface without the broadcast flag, and `tailscale0`
is a point-to-point tun device that does not have it. With
`interfaces = lo tailscale0`, `smbd` listens on loopback only and every client
gets "connection refused".

SMB3 is the minimum protocol and encryption is required, so a session that
cannot encrypt does not connect. There is no guest access and no NetBIOS;
`nmbd` is masked.

There is no LAN share and no split-horizon DNS, because neither is necessary.
On the home LAN, Tailscale makes a direct peer-to-peer connection, so the
traffic does not go through a relay. WireGuard on the Ryzen 7 7700 encrypts at
several Gbps, which is more than the LAN and the drives can supply. If
`tailscale status` shows `relay` at home, fix that.

| Share         | Path                       | Notes                                                      |
| ------------- | -------------------------- | ---------------------------------------------------------- |
| `storage`     | `/mnt/storage`             | the pooled array; `timemachine` and `.DS_Store` are vetoed |
| `timemachine` | `/mnt/storage/timemachine` | 2 TB cap, 0700                                             |

Clients cannot see or create a `.DS_Store` file on `storage`, so Finder does
not save per-folder view settings there. `delete veto files` is on, so a
client can delete a folder that still holds an old `.DS_Store` on disk.

## File names

SMB does not permit the characters `: ? " * < > |` in a name, but Linux and
macOS do. macOS sends a private Unicode character for each one.
`fruit:encoding = native` makes Samba store the real character, so den and the
Mac show the same name.

- Finder shows `:` as `/`. The name on den has `:`.
- A name that ends with a dot or a space still shows as a code on the Mac.
- macOS cannot open a name that stores an accent as a separate character.

To find and repair names with split accents, line breaks or trailing spaces,
run `python3 ~/data/cleanup/fix-names.py` on den. Add `go` to do the renames.

## Connect

From macOS, `Go` → `Connect to Server`:

```
smb://den/storage
```

The user is `dmikalova`. The password is **not** the login password: Samba
keeps its own database. It is `SAMBA_PASSWORD` in the `den-host` secret, and
the Mac keychain should hold it after the first connection.

For Time Machine, connect to `smb://den/timemachine` first, then pick it in
System Settings. The share advertises itself as a Time Machine target, so it
appears in the list once mounted.

## Password

`den-samba.service` writes the password into Samba's database on every boot,
from the credential systemd hands it. That is deliberate: a rebuilt host, or a
restored `/var/lib/samba`, comes back correct without anyone remembering that
it had to be set.

Rotating it means changing `SAMBA_PASSWORD` in `secrets/den.sops.json` in the
infrastructure repo, which breaks every connected client until each one is
told the new password. It is chosen rather than generated because a human
types it at a connect prompt on a device that has no other way in.

SMB has no public-key authentication. It uses NTLM or Kerberos only, so an SSH
key cannot replace the password. One shared account with one long password is
the design. To revoke access, rotate the password.

## Time Machine is not backed up

`/mnt/storage/timemachine` is excluded from kopia. It is already a backup, and
a sparsebundle rewrites bands on every run, so uploading it would cost more to
store than everything else on the host put together.

This means a Time Machine backup is protected by snapraid against a drive
dying, and by nothing against the building. That is the right trade for a copy
whose original is a laptop that leaves the house.
