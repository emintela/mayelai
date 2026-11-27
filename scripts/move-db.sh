#!/usr/bin/env bash
# Copy the production database to a new Neon database (for example one in
# AWS us-east-1, next to Fly's iad region). Run during a short maintenance
# window, after stopping the app so nothing writes in between:
#
#   fly scale count 0 -a mayelai
#   OLD_DATABASE_URL=... NEW_DATABASE_URL=... scripts/move-db.sh
#   fly secrets set DATABASE_URL=<new pooled URL> -a mayelai   (you run this)
#   fly deploy ...  (with primary_region = "iad")
#
# Use the direct (non "-pooler") connection strings here. Nothing is printed
# from the URLs. The old database is left untouched, so it is the backup.
set -euo pipefail
: "${OLD_DATABASE_URL:?set OLD_DATABASE_URL (direct, non-pooler)}"
: "${NEW_DATABASE_URL:?set NEW_DATABASE_URL (direct, non-pooler)}"
case "$OLD_DATABASE_URL$NEW_DATABASE_URL" in *-pooler.*) echo "Use the direct URLs, not -pooler ones." >&2; exit 1;; esac

dump="$(mktemp -d)/mayelai.dump"
echo "Dumping the old database…"; SECONDS=0
pg_dump --format=custom --no-owner --no-acl --dbname="$OLD_DATABASE_URL" --file="$dump"
echo "  dump took ${SECONDS}s"; echo "Restoring into the new database…"; SECONDS=0
pg_restore --no-owner --no-acl --exit-on-error --dbname="$NEW_DATABASE_URL" "$dump"

echo "  restore took ${SECONDS}s"; echo "Comparing row counts…"; SECONDS=0
counts() {
  # One connection: build "SELECT 't=' || count(*) ..." for every table, then run it.
  local url="$1" q
  q=$(psql "$url" -Atc "SELECT string_agg(format('SELECT %L || ''='' || count(*) FROM public.%I', tablename, tablename), ' UNION ALL ' ORDER BY tablename) FROM pg_tables WHERE schemaname = 'public'")
  psql "$url" -At -c "$q" | sort | tr '\n' ' '
}
old=$(counts "$OLD_DATABASE_URL"); new=$(counts "$NEW_DATABASE_URL")
echo "  counts took ${SECONDS}s"
if [ "$old" = "$new" ]; then echo "Row counts match: $new"; else echo "Row counts differ:"; echo "old: $old"; echo "new: $new"; exit 1; fi
rm -f "$dump"
