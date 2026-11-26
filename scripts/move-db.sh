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
echo "Dumping the old database…"
pg_dump --format=custom --no-owner --no-acl --dbname="$OLD_DATABASE_URL" --file="$dump"
echo "Restoring into the new database…"
pg_restore --no-owner --no-acl --exit-on-error --dbname="$NEW_DATABASE_URL" "$dump"

echo "Comparing row counts…"
counts() {
  local url="$1" out="" t n
  for t in $(psql "$url" -Atc "SELECT tablename FROM pg_tables WHERE schemaname = 'public' ORDER BY 1"); do
    n=$(psql "$url" -Atc "SELECT count(*) FROM public.\"$t\"")
    out+="$t=$n "
  done
  echo "$out"
}
old=$(counts "$OLD_DATABASE_URL"); new=$(counts "$NEW_DATABASE_URL")
if [ "$old" = "$new" ]; then echo "Row counts match: $new"; else echo "Row counts differ:"; echo "old: $old"; echo "new: $new"; exit 1; fi
rm -f "$dump"
