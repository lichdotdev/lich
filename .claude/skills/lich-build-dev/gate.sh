#!/bin/bash
# gate.sh STEP...: runs one gate step (gate.sh go test ./...) in the memory jail every session on this machine
# shares, sized from its RAM and cores. Start as many as you like: a step waits here until the machine has room.
# Exit 137 or "signal: killed" is the jail running out of memory, not a failing test: run the step again.
[ $# -gt 0 ] || { sed -n 2,4p "$0"; exit 2; }
# Short on purpose: the tests get it as TMPDIR, and Unix socket paths stop at 108 bytes.
T=/var/tmp/lich-gate
mkdir -p "$T" || exit 1

GB=$((1024 * 1024)) # in kB, the unit of /proc/meminfo
mem() { awk -v k="$1:" '$1 == k { print $2 }' /proc/meminfo; }
total=$(mem MemTotal)
cores=$(nproc)

# Measured on 20 cores and 32 GB: at half the cores the machine passed 80% with lich and its agents running.
jail=$((total * 3 / 10))
[ "$jail" -ge $((6 * GB)) ] || jail=$((6 * GB)) # what one step alone may need
slots=$(((jail + 2 * GB - 1) / (2 * GB)))
[ "$slots" -le $((cores / 4)) ] || slots=$((cores / 4))
[ "$slots" -ge 1 ] || slots=1
systemctl --user set-property --runtime lichgate.slice \
  MemoryMax="${jail}K" MemorySwapMax=1G CPUQuota="$((cores * 40))%" || exit 1

# A step peaks near 3 GB; 20% of the RAM stays free on top of it.
room() { [ "$(mem MemAvailable)" -ge $((total / 5 + 3 * GB)) ]; }

# The first slot asks for no room, so a small or busy machine still runs one step at a time.
take_slot() {
  local n
  for n in $(seq "$slots"); do
    [ "$n" -eq 1 ] || room || return 1
    exec 9>>"$T/slot$n.lock"
    flock -n 9 && return 0
    exec 9>&-
  done
  return 1
}
if ! take_slot; then
  echo "gate.sh: waiting for room, this is not a hang: $*" >&2
  until take_slot; do sleep 1; done
fi

systemd-run --user --scope --quiet --slice=lichgate.slice -p MemoryMax=6G -p MemorySwapMax=1G --nice=10 \
  env GOTMPDIR="$T" TMPDIR="$T" GOFLAGS=-p=2 "$@" 9>&-
