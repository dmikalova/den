# Restarts each Paseo instance on the image of its quadlet.
set -euo pipefail

HOME="$(getent passwd "$(id -u)" | cut -d: -f6)"
export HOME
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"

systemctl --user daemon-reload
for app in paseo paseo-work; do
  want="$(sed -n 's/^Image=//p' "${HOME}/.config/containers/systemd/${app}.container")"
  have="$(podman inspect --format '{{.ImageName}}' "${app}" 2>/dev/null)" || continue
  if [ "${want}" != "${have}" ]; then
    # Pull first, so the unit start does not time out on a large image.
    podman pull -q "${want}"
    systemctl --user restart "${app}.service"
  fi
done
