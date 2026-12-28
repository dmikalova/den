# Succeeds when the running Jellyfin container has another image than its quadlet.
HOME="$(getent passwd "$(id -u)" | cut -d: -f6)"
export HOME
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"

want="$(sed -n 's/^Image=//p' "${HOME}/.config/containers/systemd/jellyfin.container")"
have="$(podman inspect --format '{{.ImageName}}' jellyfin 2>/dev/null)" || exit 1
[ "${want}" != "${have}" ]
