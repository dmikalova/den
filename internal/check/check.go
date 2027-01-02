// Package check holds den's smoke checks: a short list of assertions about a
// converged host.
//
// These do not replace mgmt. mgmt decides what the host should be and makes it
// so, and anything mgmt manages is already guaranteed by the next converge.
// The checks exist for the two things a converge cannot tell you: whether the
// result actually works, and whether the host has drifted since.
//
// The list is deliberately short. Every check added here is a check that can
// break for reasons that do not matter, and a suite nobody trusts is worse
// than no suite.
package check

import (
	"fmt"
	"strings"

	"github.com/dmikalova/den/v3/internal/storage"
)

// Check is one assertion. Test is shell that exits zero when the host is in
// the wanted state; its output is discarded.
type Check struct {
	Name string
	Test string
}

// Result pairs a check with how it went.
type Result struct {
	Name string
	OK   bool
}

// List returns the smoke checks for a host whose login account is user.
func List(user string) []Check {
	store := fmt.Sprintf("/home/%s/.local/share/containers", user)
	checks := mounts()
	// A bind mount's FSROOT is the subvolume plus the directory it binds.
	checks = append(checks, Check{
		"containers on " + storage.ContainerStore,
		`[ "$(findmnt -no FSROOT ` + store + `)" = /@cache/containers ]`,
	})
	return append(checks, []Check{
		// Installed is not the same as working: rootless podman fails on a
		// missing subuid range or a store the user cannot write.
		{"podman rootless", `[ "$(podman info --format '{{.Host.Security.Rootless}}')" = true ]`},
		{"linger enabled", `[ -e /var/lib/systemd/linger/` + user + ` ]`},
		{
			"unprivileged ports from 80",
			`[ "$(sysctl -n net.ipv4.ip_unprivileged_port_start)" = 80 ]`,
		},

		{"tailscale running", `tailscale status`},
		{"reconcile timer enabled", `systemctl is-enabled den-reconcile.timer`},
		{"unattended upgrades active", `systemctl is-active unattended-upgrades`},
		{"swap active", `swapon --show --noheadings | grep -q .`},

		// A timer that is enabled says a backup is scheduled. A repository
		// that answers says there is something to restore from, which is the
		// part that is easy to be wrong about.
		{"backup timer enabled", `systemctl is-enabled kopia-backup.timer`},
		{"restore drill timer enabled", `systemctl is-enabled kopia-restore-drill.timer`},
		// The state directory is 0700 root, so this is the one check that
		// cannot be made as the login user.
		{"backup repository connected", `sudo -n test -s /var/lib/kopia/repository.config`},

		// The ping is the only signal that a job ran at all, and both ways it
		// can break are silent. A den older than the ping subcommand makes
		// every ExecStartPost= a no-op, and an empty directory means the
		// secret never carried a URL. Neither shows up as a failed unit.
		{"den can ping", `den 2>&1 | grep -q '^  den ping '`},
		{
			"healthcheck urls present",
			`sudo -n sh -c 'ls -A /etc/den/healthcheck 2>/dev/null | grep -q .'`,
		},

		// Active is not enough: an smbd that listens on loopback alone is
		// active and unreachable, which is how bind interfaces only with
		// tailscale0 failed.
		{"samba running", `systemctl is-active smbd`},
		{
			"samba listening beyond loopback",
			`ss -Htln 'sport = :445' | grep -qvE '127\.0\.0\.1|\[::1\]'`,
		},

		{"proxy running", `systemctl is-active caddy`},
		{"proxy answering", `curl -fsS -o /dev/null http://127.0.0.1/`},

		// The agent is a system unit and collects; the hub is a rootless
		// quadlet and displays. Both have to be up for metrics to exist.
		{"metrics agent running", `systemctl is-active beszel-agent`},
		// The hub can answer while it cannot reach the agent, and then it
		// records nothing.
		{
			"metrics hub connected",
			`ss -Htn state established 'sport = :45876' | grep -q .`,
		},
		{"container metrics socket", `systemctl --user is-active podman.socket`},
		{"bandwidth totals running", `systemctl is-active vnstat`},
		{"metrics answering", `curl -fsS -o /dev/null http://127.0.0.1:8090/`},
		// An anonymous request gets an empty list, not a 401.
		{
			"metrics ask for a login",
			`[ "$(curl -fsS http://127.0.0.1:8090/api/collections/systems/records | jq .totalItems)" = 0 ]`,
		},

		// Two instances of the agent orchestrator, personal and work.
		{"paseo answering", `curl -fsS -o /dev/null http://127.0.0.1:6767/api/health`},
		{"paseo-work answering", `curl -fsS -o /dev/null http://127.0.0.1:6768/api/health`},

		// The image diffusion runner. system_stats answers only after the
		// models directory is read and the card is found.
		{"comfyui answering", `curl -fsS -o /dev/null http://127.0.0.1:8188/system_stats`},

		// The video server. A 401 proves that the setup is complete: before
		// that, anyone can make the admin account.
		{"jellyfin answering", `[ "$(curl -fsS http://127.0.0.1:8096/health)" = Healthy ]`},
		{"jellyfin asks for a login", status("http://127.0.0.1:8096/System/Info", 401)},

		// An escape from the container must not land in the login account.
		{
			"jellyfin has its own ids",
			`uid=$(stat -c %u /proc/$(podman inspect jellyfin --format '{{.State.Pid}}')) && ` +
				`[ "$uid" -ge 100000 ]`,
		},
		{"jellyfin cannot reach den", egressInternetOnly("jellyfin")},
		{"jellyfin library sorted", `systemctl --user is-active den-library.timer`},

		// rTorrent maps its files MAP_SHARED, which mergerfs refuses while
		// cache.files=off. See docs/torrents.md.
		{
			"mergerfs keeps mmap",
			`v=$(getfattr --only-values -n user.mergerfs.cache.files /mnt/storage/.mergerfs) && ` +
				`[ -n "$v" ] && [ "$v" != off ]`,
		},

		// The vpn pod. A healthy tunnel is not enough: the point is that the
		// apps leave through it, so each one is asked for its address and it
		// must not be den's. See docs/vpn.md.
		{
			"vpn tunnel healthy",
			`[ "$(podman inspect gluetun --format '{{.State.Health.Status}}')" = healthy ]`,
		},
		{"rtorrent answering", rtorrentVersion},
		// A 401 is the pass: it proves that the app is up and that the login
		// is on.
		{"flood asks for a login", status("http://127.0.0.1:3000/api/client/connection-test", 401)},
		{"slskd asks for a login", status("http://127.0.0.1:5030/api/v0/application", 401)},
		{"slskd answering", `curl -fsS -o /dev/null http://127.0.0.1:5030/health`},
		// The rTorrent image has no HTTP client. Flood shares its network.
		{"torrent egress is the vpn", egressNotHome("flood")},
		{"slskd egress is the vpn", egressNotHome("slskd")},
	}...)
}

// rtorrentVersion asks rTorrent for its version over the RPC socket. The
// socket takes an SCGI request: the header as a netstring, then the XML. The
// AppArmor profile of nc on Ubuntu blocks the socket, so this uses python3.
const rtorrentVersion = `python3 -c '
import socket
body = b"<methodCall><methodName>system.client_version</methodName></methodCall>"
head = b"CONTENT_LENGTH\0%d\0SCGI\0001\0" % len(body)
s = socket.socket(socket.AF_UNIX)
s.settimeout(10)
s.connect("/srv/cache/rtorrent/rpc/rtorrent.sock")
s.sendall(b"%d:%s,%s" % (len(head), head, body))
assert b"<string>" in s.makefile("rb").read()
'`

// status passes when url answers with the HTTP status code.
func status(url string, code int) string {
	return fmt.Sprintf(`[ "$(curl -s -o /dev/null -w '%%{http_code}' %s)" = %d ]`, url, code)
}

// egressInternetOnly opens a connection from a container to the internet and
// one to den's ssh port. The first must work, so a dead container is a failure
// and not a pass.
func egressInternetOnly(container string) string {
	const dial = `podman exec %s timeout 5 bash -c 'exec 3<>/dev/tcp/%s'`
	return fmt.Sprintf(dial, container, "1.1.1.1/443") +
		" && ! " + fmt.Sprintf(dial, container, "host.containers.internal/22")
}

// egressNotHome asks a container and den for their public addresses. Both
// must answer, and the answers must differ. An empty answer fails, so a dead
// tunnel is a failure and not a pass.
func egressNotHome(container string) string {
	const ip = "https://api.ipify.org"
	return `home=$(curl -fsS -m 10 ` + ip + `) && ` +
		`vpn=$(podman exec ` + container + ` wget -T 10 -qO- ` + ip + `) && ` +
		`[ -n "$home" ] && [ -n "$vpn" ] && [ "$vpn" != "$home" ]`
}

// mounts checks that each area in the storage layout is mounted from its
// subvolume. FSROOT is the subvolume path, so this is both "is mounted" and
// "is the right subvolume" in one question.
func mounts() []Check {
	var checks []Check
	for _, a := range storage.Areas {
		if a.Subvolume == "" {
			continue
		}
		checks = append(checks, Check{
			a.Path + " on " + a.Subvolume,
			`[ "$(findmnt -no FSROOT ` + a.Path + `)" = /` + a.Subvolume + ` ]`,
		})
	}
	return checks
}

// Script renders the checks as one shell program. It is one script rather than
// one command per check so the whole run costs a single ssh round trip.
//
// No set -e: a failing check is the point, not a reason to stop.
func Script(user string) string {
	var b strings.Builder
	for _, c := range List(user) {
		fmt.Fprintf(
			&b,
			"if %s >/dev/null 2>&1; then printf 'ok\\t%s\\n'; else printf 'fail\\t%s\\n'; fi\n",
			c.Test,
			c.Name,
			c.Name,
		)
	}
	return b.String()
}

// Parse reads what Script printed. Unrecognised lines are ignored: a login
// banner or a sudo notice would otherwise read as a failure.
func Parse(out string) []Result {
	var results []Result
	for line := range strings.SplitSeq(out, "\n") {
		name, ok := strings.CutPrefix(line, "ok\t")
		if ok {
			results = append(results, Result{Name: strings.TrimSpace(name), OK: true})
			continue
		}
		if name, isFail := strings.CutPrefix(line, "fail\t"); isFail {
			results = append(results, Result{Name: strings.TrimSpace(name), OK: false})
		}
	}
	return results
}

// Failed returns the checks that did not pass.
func Failed(results []Result) []Result {
	var bad []Result
	for _, r := range results {
		if !r.OK {
			bad = append(bad, r)
		}
	}
	return bad
}
