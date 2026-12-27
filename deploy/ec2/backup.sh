#!/bin/bash
# Nightly backup of the database (BACKUP.md): one dump and its row counts, taken at the same moment.
# Keeps the 7 newest good pairs in BACKUP_DIR, then sends the new pair to S3. Run by
# sleep-backup.service, which passes BACKUP_BUCKET and BACKUP_REGION. Reads no secret.
# Any failure exits non-zero. Prints no count and no value.
set -u -o pipefail
umask 077

dir="${BACKUP_DIR:-/var/backups/sleep-planner}"
if [ -z "${BACKUP_BUCKET:-}" ] || [ -z "${BACKUP_REGION:-}" ]; then
	echo "backup: set BACKUP_BUCKET and BACKUP_REGION (/etc/sleep-planner/backup.env)" >&2
	exit 2
fi

db=sleep-planner-db-1
here=$(cd "$(dirname "$0")" && pwd)
stamp=$(date -u +%Y%m%dT%H%M%SZ)
inside="/tmp/sleep-backup-$stamp-$$.dump"
new="$dir/.new-$stamp-$$"

# ${x:?} stops with an error instead of removing something else, should x ever be empty.
clean() {
	rm -f "${new:?}.dump" "${new:?}.counts"
	docker exec "$db" rm -f "${inside:?}" >/dev/null 2>&1
}
trap clean EXIT
trap 'exit 1' HUP INT TERM
fail() {
	echo "backup: $1" >&2
	exit 1
}

mkdir -p "$dir" && chmod 700 "$dir" || fail "cannot use $dir"

# A power loss or a kill skips clean. Its half-made copies are health data that nothing else would
# remove. systemd runs one backup at a time, so none of these is in use.
rm -f "${dir:?}"/.new-*
docker exec "$db" sh -c 'rm -f /tmp/sleep-backup-*.dump' >/dev/null 2>&1

# 1. One transaction sees one moment. pg_dump gets that moment by its snapshot id, and the counts
#    run in it too, so a restored copy must match them exactly. \! fills in no psql variable, hence
#    \setenv. A failed pg_dump must stop psql with an error: 1/0 does, a psql quit would exit 0.
{
	cat <<SQL
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SELECT pg_export_snapshot() AS snap \\gset
\\setenv SNAP :snap
\\! umask 077; pg_dump -Fc --no-owner --no-acl --snapshot="\$SNAP" -U sleep -d sleep_planner -f $inside
\\if :SHELL_ERROR
SELECT 1/0;
\\endif
SQL
	cat "$here/rowcounts.sql"
	echo 'COMMIT;'
} | docker exec -i "$db" psql -X -q -At -F ' ' -v ON_ERROR_STOP=1 -U sleep -d sleep_planner >"$new.counts" ||
	fail "the dump or the row counts failed"

# 2. Out of the container, and check that it can be read.
docker exec "$db" cat "$inside" >"$new.dump" || fail "could not copy the dump out of the container"
[ -s "$new.dump" ] && [ -s "$new.counts" ] || fail "the dump or the row counts are empty"
docker exec -i "$db" pg_restore --list <"$new.dump" >/dev/null || fail "the new dump cannot be read"
mv "$new.counts" "$dir/$stamp.counts" && mv "$new.dump" "$dir/$stamp.dump" || fail "could not store the new pair"

# 3. A good new pair is on disk: keep the 7 newest. Before the upload, so a broken S3 cannot make
#    old health data pile up here.
for old in $(cd "$dir" && ls -1 | sed -n 's/^\([0-9]\{8\}T[0-9]\{6\}Z\)\.dump$/\1/p' | sort -r | tail -n +8); do
	rm -f "${dir:?}/${old:?}.dump" "${dir:?}/${old:?}.counts"
done

# 4. To S3. The role may only add new names: if-none-match makes S3 refuse one that exists.
for ext in dump counts; do
	aws s3api put-object --bucket "$BACKUP_BUCKET" --key "db/$stamp.$ext" --body "$dir/$stamp.$ext" \
		--if-none-match '*' --region "$BACKUP_REGION" >/dev/null || fail "$stamp.$ext did not reach S3 (it is still in $dir)"
done
echo "backup: $stamp stored here and in S3"
