#!/bin/sh
set -eu
# A marker file is written by the worker once its scheduler has initialized.
test -f /tmp/agora-worker-live
