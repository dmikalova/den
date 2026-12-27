set -euo pipefail

# mgmt hands its exec resources a bare environment: no HOME, no bus address.
# Derive both rather than assume them. Without HOME, set -u fails this script
# on the last line, after the work is already done, so the sentinel is never
# written and every later run repeats a nine gigabyte pull.
HOME="$(getent passwd "$(id -u)" | cut -d: -f6)"
export HOME
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"

# Quadlets are not enabled the way ordinary units are. A generator reads the
# .container file at daemon-reload and writes the service, so the reload is
# what installs it and [Install] in the file is what starts it at boot. There
# is no llama-swap.service on disk to enable, and trying produces a unit not
# found.
#
# restart, not start: start is a no-op on a unit that is already running, so a
# change to a .container file would be written and never taken up. This script
# only runs when its sentinel is bumped, which is exactly when the file did
# change, so the restart is never gratuitous.
# llama-swap replaced Ollama. mgmt does not delete the old quadlet, and a
# running Ollama would hold port 11434, so stop it and remove its files once.
# The old weights in /srv/cache/models/ollama are left for a manual delete.
systemctl --user stop ollama.service 2>/dev/null || true
rm -f "${HOME}/.config/containers/systemd/ollama.container"
rm -rf "${HOME}/.config/containers/systemd/ollama.container.d"

systemctl --user daemon-reload

# /srv/appdata/beszel and the hub's key pair are made by the host layer, so
# the hub adopts a key the agent already trusts instead of generating its own.
#
# The hub goes first. It is what reports a failed llama-swap, so a llama-swap
# that cannot start must not keep it down.
systemctl --user restart beszel.service

# The weights are not in the image. Download them here, so the first agent
# turn does not block on 23 GiB, and only when the file is missing or wrong.
# The revision and the hash are pinned, so the file never changes under a
# working config. llama-swap starts llama-server at the first request, so the
# file must be in place before that, not before llama-swap.
model=/srv/cache/models/llama/flint-UD-Q4_K_XL.gguf
model_sha=63c2ecc461ca545134b670c660e76fa20f47240f8d39b6510bfd21c4dd6e072f
model_url=https://huggingface.co/unsloth/flint-GGUF/resolve/20468edfc38ab43d6914cc88b08cbecb05d0fc62/flint-UD-Q4_K_XL.gguf
if ! echo "${model_sha}  ${model}" | sha256sum -c --status 2>/dev/null; then
  curl -fL --retry 3 -o "${model}.part" "${model_url}"
  echo "${model_sha}  ${model}.part" | sha256sum -c --status
  mv "${model}.part" "${model}"
fi

systemctl --user restart llama-swap.service

# ComfyUI shares the card with llama-swap and needs no secrets. Its weights are
# fetched by hand, see docs/comfyui.md.
systemctl --user reset-failed comfyui.service || true
systemctl --user restart comfyui.service

# Jellyfin shares the card too. Its login is in an env file that
# den-user-env.service writes.
if [ -f /run/den-env/jellyfin.env ]; then
  systemctl --user reset-failed jellyfin.service || true
  systemctl --user restart jellyfin.service
else
  echo "quadlets: /run/den-env/jellyfin.env is missing; jellyfin starts at the next boot" >&2
fi

# Paseo reads its secrets from an env file that den-user-env.service writes.
# On a new install that file comes at the first boot with the sealed key, and
# [Install] starts Paseo then. Until that boot, there is nothing to start.
for app in paseo paseo-work; do
  if [ -f "/run/den-env/${app}.env" ]; then
    systemctl --user reset-failed "${app}.service" || true
    systemctl --user restart "${app}.service"
  else
    echo "quadlets: /run/den-env/${app}.env is missing; ${app} starts at the next boot" >&2
  fi
done

# The vpn pod has no tunnel without the AirVPN keys, and its units have a
# condition on the env file. A restart of the pod stops every container in it
# and starts them again on the new files, gluetun first.
if [ -f /run/den-env/gluetun.env ]; then
  systemctl --user reset-failed vpn-pod.service gluetun.service rtorrent.service flood.service slskd.service || true
  systemctl --user restart vpn-pod.service
else
  echo "quadlets: /run/den-env/gluetun.env is missing; the vpn pod starts at the next boot" >&2
fi

# The deck crawler, the index build and the locales publish read their keys
# from an env file that den-user-env.service writes. Until that file exists,
# there is nothing to start.
if [ -f /run/den-env/keyforge-data.env ]; then
  systemctl --user reset-failed keyforge-data.service || true
  systemctl --user restart keyforge-data.service
  systemctl --user reset-failed keyforge-data-index.service || true
  systemctl --user restart keyforge-data-index.service
  systemctl --user reset-failed keyforge-data-locales.service || true
  systemctl --user restart keyforge-data-locales.service
else
  echo "quadlets: /run/den-env/keyforge-data.env is missing; keyforge-data starts at the next boot" >&2
fi

mkdir -p "${HOME}/.local/state/den"
rm -f "${HOME}"/.local/state/den/quadlets-v*
touch "${HOME}/.local/state/den/quadlets-v43"
