# Restarts each Paseo instance on the image of its quadlet, when no agent of
# the instance works. paseo-image.timer runs it. A reconcile does not, so a
# deploy never waits for an agent. See docs/paseo.md.
set -euo pipefail

quadlets="${HOME}/.config/containers/systemd"
gap="${PASEO_IMAGE_GAP:-30}"
patience="${PASEO_IMAGE_PATIENCE:-600}"

# The number of agents and helpers that work. A turn, and a command that runs
# in the background after a turn, both count.
#
# An agent that waits for an answer also has the status "running". After
# ${patience} seconds without an answer it does not count: Paseo tells it after
# the restart to ask again. The pause keeps a question that the user reads now.
working() {
  local agents requests
  agents="$(podman exec "$1" timeout 30 paseo ls --background --json)" || return 1
  requests="$(podman exec "$1" timeout 30 paseo permit ls --json)" || return 1
  jq -n --argjson agents "${agents}" --argjson requests "${requests}" \
    --argjson patience "${patience}" '
    def age: now - (.updatedAt | sub("\\.[0-9]+"; "") | fromdateiso8601);
    ($requests | map(.agentId)) as $asking
    | [$agents[]
        | select(.status == "running" or .status == "initializing" or (.backgroundWork.count // 0) > 0)
        | select((.status == "running" and (.backgroundWork.count // 0) == 0
            and (.id | IN($asking[])) and age > $patience) | not)]
    | length'
}

for app in paseo paseo-work; do
  want="$(sed -n 's/^Image=//p' "${quadlets}/${app}.container")"
  have="$(podman inspect --format '{{.ImageName}}' "${app}" 2>/dev/null)" || continue
  [ "${want}" != "${have}" ] || continue

  # Pull first, so the restart is short and the unit start does not time out.
  podman image exists "${want}" || podman pull -q "${want}"

  # A thread is idle for a moment between two turns. Thus look two times.
  busy=0
  for pause in 0 "${gap}"; do
    sleep "${pause}"
    # An empty answer is not a zero.
    if ! busy="$(working "${app}")" || ! [[ "${busy}" =~ ^[0-9]+$ ]]; then
      echo "<4>paseo-image: ${app} does not list its agents; no restart"
      continue 2
    fi
    if [ "${busy}" -gt 0 ]; then
      echo "<5>paseo-image: ${app} waits for ${busy} agents before ${want}"
      continue 2
    fi
  done

  echo "<5>paseo-image: ${app} restarts on ${want}"
  systemctl --user daemon-reload
  systemctl --user restart "${app}.service"
done
