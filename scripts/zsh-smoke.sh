#!/usr/bin/env bash
# Smoke test for the zsh probe: no real zsh session required.
# Runs a few commands under bash; the point is that the probe loads and
# attaches cleanly (exit 0) on a system where /bin/zsh exists.
set -u
if [ ! -x /bin/zsh ]; then
    echo "zsh-not-installed (probe will report a clear attach error)"
    exit 0
fi
/bin/zsh -c 'echo zsh-smoke-line'
echo "zsh-smoke-command-sent"
