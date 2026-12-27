# Succeeds when a running Paseo container has another image than its quadlet.
HOME="$(getent passwd "$(id -u)" | cut -d: -f6)"
export HOME
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"

for app in paseo paseo-work; do
  want="$(sed -n 's/^Image=//p' "${HOME}/.config/containers/systemd/${app}.container")"
  have="$(podman inspect --format '{{.ImageName}}' "${app}" 2>/dev/null)" || continue
  if [ "${want}" != "${have}" ]; then
    exit 0
  fi
done
exit 1
