#!/bin/sh
# Runs once, when the Postgres volume is initialized (docker-entrypoint-initdb.d).
# Creates the extra databases next to $POSTGRES_DB, owned by the app user.
set -eu
for db in atlas_dev open_diocese_test; do
	psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
		-c "CREATE DATABASE \"$db\" OWNER \"$POSTGRES_USER\""
done
