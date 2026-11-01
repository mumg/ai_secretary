#!/bin/sh
# Keep PostgreSQL attached to launchd, and turn logout/shutdown into a fast,
# clean database stop. Bare SIGTERM requests PostgreSQL's smart shutdown,
# which can wait indefinitely for clients that are also shutting down.
child=
stopping=0
stop_database() {
  trap '' TERM INT HUP
  stopping=1
  if [ -n "$child" ]; then kill -INT "$child" 2>/dev/null || :; fi
}
trap stop_database TERM INT HUP
"$@" &
child=$!
if [ "$stopping" = 1 ]; then kill -INT "$child" 2>/dev/null || :; fi
while :; do
  wait "$child"
  result=$?
  # A signal can interrupt wait before the child has finished its checkpoint.
  if ! kill -0 "$child" 2>/dev/null; then break; fi
done
exit "$result"
