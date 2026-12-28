# The web layer

Caddy is the only thing on den that listens for HTTP. Everything with a web
interface binds `127.0.0.1` and is reached through it.

That ordering is deliberate and it came before the first container: with a
proxy in place, adding an app is one block in one file. Without it, every app
invents its own port, its own TLS story and its own answer to who may reach
it.

## Reach

Caddy serves `den.mklv.tech` and `*.den.mklv.tech` over HTTPS with real
certificates. The names resolve publicly; the addresses they resolve to are
tailnet addresses, so a stranger can look den up and still not reach it.

The certificate is issued by ACME over DNS-01. HTTP-01 is not an option,
because answering it means being reachable from the public internet, which is
the thing this host is not. den writes the challenge record into its own
delegated Cloud DNS zone with the same GCP account it already holds. See
[ADR 0010](https://github.com/dmikalova/infrastructure/blob/main/docs/adr/0010-den-serves-its-own-names-from-a-delegated-zone.md).

Port 80 still listens, and redirects to `https://den.mklv.tech`. It is kept so
the tailnet IP and the MagicDNS name lead somewhere, and so there is a way
back in if a renewal fails.

Two things keep it to the tailnet:

- `ufw` denies inbound from the LAN except ssh and mDNS.
- Caddy answers `403` to any source outside `100.64.0.0/10` and loopback.

The second exists because the first is one `ufw reset` away from being wrong.

## Adding an app

Give it a name, not a path. An app that assumes it owns `/` is the common
case, and rewriting its links is work that never ends.

Add the name to `services` in `infrastructure/den/dns/main.tf`, then add a
matcher to [mgmt/files/etc/caddy/Caddyfile](../mgmt/files/etc/caddy/Caddyfile):

```caddyfile
@thing host thing.den.mklv.tech
handle @thing {
    reverse_proxy 127.0.0.1:8080
}
```

The wildcard certificate already covers the name, so there is nothing to issue.

Add it to [files/srv/www/den/index.html](../mgmt/files/srv/www/den/index.html)
too; that page is what `den.mklv.tech` serves and it is hand-written.

`den-caddy-reload.path` watches the Caddyfile and reloads Caddy when it
changes, so there is no sentinel to bump and nothing to remember. A bad config
fails the reload unit and leaves the running config in place, so the proxy does
not go down for a typo.

## The binary

Caddy is built by `caddyserver.com` on request with
`caddy-dns/googleclouddns` compiled in, because Caddy has no runtime plugin
loading and a stock binary cannot do DNS-01 at all. That is why den owns
`caddy.service` rather than taking the one the apt package shipped: the
package would replace the binary on its next upgrade.

The plugin version is pinned in
[files/scripts/caddy-install.sh](../mgmt/files/scripts/caddy-install.sh). The
Caddy version is whatever the build API calls current at install time; the
sentinel is what stops it drifting.

The unit takes the TPM-sealed GCP key through `LoadCredentialEncrypted`, the
same key `den-secrets.service` uses. The account can write den's zone and
nothing else.

## Beszel

Beszel is at `https://beszel.den.mklv.tech`.

It replaces Netdata, which Ubuntu dropped from its archive before 26.04 with
no replacement. The swap is also an improvement: the thing that breaks on den
is systemd, not the CPU. `kopia-backup.timer` does not fire, `den-samba.service`
dies, `den-reconcile` wedges. Beszel reports unit state, restart counts and the
tail of each unit's journal. Netdata reported none of that.

Beszel has two halves.

The agent is in the host layer, not a container, because its job is to see the
host: SMART health, drive temperatures, mergerfs mounts and NVIDIA state are
all things a container would be fighting its own isolation to reach. It runs
as root for the raw-device reads SMART needs, and in the `systemd-journal`
group for the logs. It listens on `127.0.0.1:45876`, and the hub reaches it
there over SSH. Both ends are on this host, so that connection never leaves
loopback.

A container has its own loopback, so `Network=pasta:-T,45876` in
`beszel.container` maps that port to the loopback of den. Without it, the hub
shows den as down and records nothing.

The agent reads the metrics of each container from the rootless Podman socket,
`/run/user/1000/podman/podman.sock`. The user layer enables `podman.socket`.

The hub is a rootless quadlet in the user layer, like every other app. It
binds `127.0.0.1:8090` and keeps a PocketBase database on `/srv/appdata/beszel`,
so it is backed up with everything else there.

Unlike Netdata, the hub is a full admin panel over a database, so it stays
loopback-only and behind Caddy's tailnet check. `APP_URL` tells it the name it
is reached by, because the links it builds are absolute and it would otherwise
guess `localhost:8090`.

The agent authenticates the hub with the hub's public key. Nothing in this
feature is a secret and nothing is copied: both halves sit on this host at
`/srv/appdata/beszel/id_ed25519`, and the agent reads the `.pub` half in place.

The hub would normally generate that pair on its own first start, which would
leave the agent with nothing to trust until someone had copied a key out of a
web UI. It reuses a key it finds instead, so `beszel-hub.sh` writes the pair
before the hub has ever run. The agent is handed a key on the same pass that
installs it.

The private half never leaves den. `/srv/appdata` is backed up, so the pair
survives a rebuild along with the hub's database rather than every agent
registration being invalidated.

The system den monitors is declared in `mgmt/files/srv/appdata/beszel/config.yml`,
which the hub syncs into its database on every start and prunes against, so
that file is the whole list. Nothing is registered by hand.

Log in with `BESZEL_USERNAME` and `BESZEL_PASSWORD` from
`secrets/den.sops.json` in the infrastructure repo.

The hub makes two accounts with that name during its first migration, from
`USER_EMAIL` and `USER_PASSWORD`: the login, and the superuser of the PocketBase
panel at `/_/`. `beszel-hub.sh` generates `USER_PASSWORD` and keeps it at
`/srv/appdata/beszel/hub.env`. At each start of the hub, `den-app-login` uses the
superuser to give the login the name and the password from the secrets path. To
change them, change them in the infrastructure repo, then restart `den-secrets`,
`den-user-env` and `beszel`.

The array members and parity are separate filesystems, so the agent unit names
them in `EXTRA_FILESYSTEMS`. Without that only the mergerfs pool is reported
and a single failing disk is invisible. btrfs pools are discovered on their
own; scrub status and per-subvolume usage are not reported, so those stay a
`snapraid`/`snapper` matter.

### Bandwidth

| Question                            | Tool                               |
| ----------------------------------- | ---------------------------------- |
| How much data in a day or a month?  | `vnstat -d` or `vnstat -m`, on den |
| Which container used the bandwidth? | The container charts in Beszel     |

- `vnstat` counts all traffic on `enp8s0`, which includes the local network.
  The total from the ISP also includes the other devices in the home.
- The containers in the vpn pod share one network. Beszel shows the same
  figure for each of them. Do not add these figures together.

### Alerts

Beszel can send its own alerts. Alerting on den is `den-notify@`, which reports
failed units to Discord; Beszel is for looking at after something has already
said that there is a problem.
