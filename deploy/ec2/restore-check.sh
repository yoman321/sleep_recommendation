#!/bin/bash
# restore-check.sh [dump]: proves a backup can be restored (BACKUP.md). Default: the newest one here.
# Restores it into a throwaway Postgres with no network, counts the rows, and compares them with the
# .counts file saved next to the dump. Prints SAME, or the tables that differ. Never touches the live
# database.
set -u -o pipefail
umask 077

dir="${BACKUP_DIR:-/var/backups/sleep-planner}"
here=$(cd "$(dirname "$0")" && pwd)
fail() {
	echo "restore-check: $1" >&2
	exit 1
}

dump="${1:-}"
[ -n "$dump" ] || dump=$(ls -1 "$dir"/*.dump 2>/dev/null | sort | tail -n 1)
[ -n "$dump" ] && [ -f "$dump" ] || fail "no dump found in $dir"
counts="${dump%.dump}.counts"
[ -f "$counts" ] || fail "no $counts to compare with"

box="sleep-restore-check-$$"
got=$(mktemp) || fail "no temp file"
started=""
clean() {
	rm -f "${got:?}"
	# -v: the restored health data goes with the container. (--rm does the same after a power loss.)
	[ -z "$started" ] || docker rm -f -v "$box" >/dev/null 2>&1
}
trap clean EXIT
trap 'exit 1' HUP INT TERM

echo "restore-check: $(basename "$dump")"
started=1
docker run -d --rm --name "$box" --network none --memory 512m -e POSTGRES_HOST_AUTH_METHOD=trust \
	-e POSTGRES_USER=sleep -e POSTGRES_DB=sleep_planner postgres:16-alpine >/dev/null || fail "could not start the throwaway Postgres"
tries=0
# Over TCP: the first-start server listens on the socket only.
until docker exec "$box" pg_isready -q -h 127.0.0.1 -U sleep -d sleep_planner; do
	tries=$((tries + 1))
	[ "$tries" -lt 60 ] || fail "the throwaway Postgres did not start"
	sleep 1
done
docker exec -i "$box" pg_restore --exit-on-error --no-owner --no-acl -U sleep -d sleep_planner <"$dump" || fail "the restore failed"
docker exec -i "$box" psql -X -q -At -F ' ' -v ON_ERROR_STOP=1 -U sleep -d sleep_planner <"$here/rowcounts.sql" >"$got" || fail "could not count the rows"

if cmp -s "$counts" "$got"; then
	echo SAME
	exit 0
fi
echo "These differ from the saved counts:"
diff "$counts" "$got" | sed -n 's/^[<>] \([^ ]*\) .*/  \1/p' | sort -u
fail "the restored copy does not match"
