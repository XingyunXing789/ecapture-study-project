#!/usr/bin/env bash
# Smoke test for the mysql probe: no mysqld required.
# Copies cat to a binary named "mysqld" (comm matches the probe's default
# filter) and feeds it MySQL packets through a pipe, producing read() calls.
set -u
cp /bin/cat /tmp/mysqld
# Packet: 3-byte length (9), sequence 0, COM_QUERY (0x03), then SQL text.
printf '\x09\x00\x00\x00\x03SELECT 1' | /tmp/mysqld >/dev/null
# Packet: 3-byte length (1), sequence 0, COM_PING (0x0e).
printf '\x01\x00\x00\x00\x0e' | /tmp/mysqld >/dev/null
echo "smoke-payloads-sent"
