#!/bin/bash
# Enable and start the Beszel agent.
#
# Started here, unlike den-samba.service: beszel-hub.sh has already written
# the key this agent trusts, so there is nothing left to wait for.
set -euo pipefail

systemctl daemon-reload
systemctl enable beszel-agent.service
# A running agent keeps its old environment until a restart.
systemctl restart beszel-agent.service

rm -f /var/lib/den/beszel-agent-units-v*
touch /var/lib/den/beszel-agent-units-v2
