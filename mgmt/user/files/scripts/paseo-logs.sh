# Copies the last day of the service logs into the cache of the personal Paseo
# instance, so that its agents can check a deploy. See docs/paseo.md.
#
# The agents can write to the target folder. A link that they put there must
# not send a copy to another file of this user. systemd cannot prevent that:
# its sandbox options have no effect in a user service on Ubuntu. Thus the
# script checks the real folder, and noclobber opens each file as a new one.
set -euo pipefail
set -o noclobber

dir=/srv/cache/paseo/cache/den-logs
mkdir -p "${dir}"
cd -P "${dir}"
if [ "$(pwd -P)" != "${dir}" ]; then
  echo "<3>paseo-logs: ${dir} is a link" >&2
  exit 1
fi

# The rename is atomic, so a reader never sees a part of a file.
copy() {
  local name="$1"
  shift
  rm -rf -- "./.${name}.tmp"
  journalctl --user --quiet --no-pager --output=short-iso --since=-1d "$@" >"./.${name}.tmp"
  mv -fT -- "./.${name}.tmp" "./${name}.log"
}

# The two Paseo instances are not in the list. The personal agents must not
# read the work instance, and an agent does not need its own daemon log.
for unit in beszel comfyui flood gluetun jellyfin keyforge-data \
  keyforge-data-dates keyforge-data-index keyforge-data-locales keyforge-data-tidy llama-swap \
  paseo-image rtorrent slskd; do
  copy "${unit}" --unit="${unit}"
done
# Only the user layer of the reconcile writes to this journal.
copy den-reconcile --identifier=den-reconcile
