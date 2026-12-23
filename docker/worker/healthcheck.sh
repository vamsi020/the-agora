#!/bin/sh
set -eu
# The marker is refreshed hourly; stale means the scheduler is no longer advancing.
marker=/tmp/agora-worker-live
test -f "$marker"
now=$(date -u +%s)
modified=$(stat -c %Y "$marker")
[ $((now - modified)) -le 3700 ]
