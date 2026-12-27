#!/usr/bin/env bash
# Run the real DDL and persistence suite on disposable MySQL 8 and PostgreSQL 16.
set -euo pipefail
cd "$(dirname "$0")/.."

# Do not inherit a developer's DSN, database selector or per-driver credentials.
for key in ${!KB_TEST_@}; do unset "$key"; done
export KB_TEST_HOST=127.0.0.1 KB_TEST_USER=kubuddy KB_TEST_DB=kubuddy
KB_TEST_PASS="$(openssl rand -hex 20)"
export KB_TEST_PASS
mysql_id=''
pg_id=''
cleanup() {
  if [[ -n "$mysql_id" ]]; then docker rm -f "$mysql_id" >/dev/null; fi
  if [[ -n "$pg_id" ]]; then docker rm -f "$pg_id" >/dev/null; fi
}
trap cleanup EXIT

mysql_id="$(MYSQL_PASSWORD="$KB_TEST_PASS" docker run -d -p 127.0.0.1::3306 \
  -e MYSQL_RANDOM_ROOT_PASSWORD=yes -e MYSQL_DATABASE="$KB_TEST_DB" \
  -e MYSQL_USER="$KB_TEST_USER" -e MYSQL_PASSWORD \
  mysql@sha256:7dcddc01f13bab2f15cde676d44d01f61fc9f99fe7785e86196dfc07d358ae2b)"
pg_id="$(POSTGRES_PASSWORD="$KB_TEST_PASS" docker run -d -p 127.0.0.1::5432 \
  -e POSTGRES_DB="$KB_TEST_DB" -e POSTGRES_USER="$KB_TEST_USER" -e POSTGRES_PASSWORD \
  postgres@sha256:e7642ac3e515e24afb33f63eb6a21f3326e4c0ae6110129f5ef206ee48502c93)"

local_port() {
  local addr
  addr="$(docker port "$1" "$2/tcp")"
  [[ "$addr" =~ ^127\.0\.0\.1:([0-9]+)$ ]] || return 1
  printf '%s' "${BASH_REMATCH[1]}"
}
KB_TEST_MYSQL_PORT="$(local_port "$mysql_id" 3306)"
KB_TEST_PG_PORT="$(local_port "$pg_id" 5432)"
export KB_TEST_MYSQL_PORT KB_TEST_PG_PORT

wait_for_db() {
  local cid="$1"
  shift
  for ((i=0; i<120; i++)); do
    if docker exec "$cid" "$@" >/dev/null 2>&1; then return 0; fi
    sleep 1
  done
  echo "Database startup timed out ($cid)" >&2
  return 1
}
wait_for_db "$mysql_id" mysqladmin -h 127.0.0.1 --silent ping
wait_for_db "$pg_id" pg_isready -h 127.0.0.1 -U "$KB_TEST_USER" -d "$KB_TEST_DB"

make test-db
