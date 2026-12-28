# Restarts Jellyfin on the image of its quadlet.
set -euo pipefail

HOME="$(getent passwd "$(id -u)" | cut -d: -f6)"
export HOME
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"

# Pull first, so the unit start does not time out on a large image.
podman pull -q "$(sed -n 's/^Image=//p' "${HOME}/.config/containers/systemd/jellyfin.container")"
systemctl --user daemon-reload
systemctl --user restart jellyfin.service
