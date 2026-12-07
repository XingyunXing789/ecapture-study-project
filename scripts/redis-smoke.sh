#!/usr/bin/env bash
# Smoke test for the redis probe: no redis-server required.
# Copies cat to a binary named "redis-fake" (comm matches the probe's
# "redis" prefix filter) and feeds it RESP payloads through a pipe, which
# produces read() syscalls the probe intercepts.
set -u
cp /bin/cat /tmp/redis-fake
printf '*2\r\n$4\r\nping\r\n' | /tmp/redis-fake >/dev/null
printf '*3\r\n$3\r\nset\r\n$1\r\nk\r\n$1\r\nv\r\n' | /tmp/redis-fake >/dev/null
echo "smoke-payloads-sent"
