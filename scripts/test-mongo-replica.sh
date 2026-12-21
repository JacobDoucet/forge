#!/usr/bin/env bash
# The failCommand test fixture must not share a network or a database.
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# Use a lowercase path (the Mongo driver normalizes hostnames).
private="/tmp/forge-rs-$(cat /proc/sys/kernel/random/uuid)"
mkdir -m 700 "$private"
cid=
cleanup() {
  local rc=$?
  trap - EXIT
  if [[ -n "$cid" ]]; then docker rm -fv "$cid" >/dev/null || rc=1; fi
  rm -rf -- "$private" || rc=1
  exit "$rc"
}
trap cleanup EXIT
trap 'exit 1' INT TERM
# Only this private parent is traversable by our user. The container runs
# as the host user so no world-writable socket or elevated mount is needed.
mkdir "$private/socket"
cid="$(docker run -d --network none --user "$(id -u):$(id -g)" \
    --mount "type=bind,src=$private/socket,dst=/run/forge" \
    --tmpfs /data/db:rw,size=768m,mode=1777 \
    mongo:7 mongod --replSet forgeTest --bind_ip 127.0.0.1 --unixSocketPrefix /run/forge \
    --setParameter enableTestCommands=1 --oplogSize 64 --wiredTigerCacheSizeGB 0.25)"
query() { docker exec -e HOME=/tmp "$cid" mongosh --quiet --eval "$1"; }
for attempt in {1..30}; do
  if query 'quit(db.adminCommand({ping:1}).ok===1 ? 0 : 1)' >/dev/null 2>&1; then break; fi
  sleep 1
done
query 'quit(rs.initiate({_id:"forgeTest",members:[{_id:0,host:"localhost:27017"}]}).ok===1 ? 0 : 1)'
for attempt in {1..30}; do
  if query 'const h=db.hello(); quit(h.isWritablePrimary && h.setName==="forgeTest" ? 0 : 1)' >/dev/null; then
    socket="$private/socket/mongodb-27017.sock"
    test -S "$socket"
    unset FORGE_TEST_MONGO_URI
    export FORGE_TEST_REPLICA_SOCKET="$socket"
    cd "$root/example/apps/backend"
    go test -count=1 -timeout=3m -run '^TestTransactionReplica' "$@" ./compatibility
    exit 0
  fi
  sleep 1
done
echo 'MongoDB replica set did not elect a primary' >&2
exit 1
