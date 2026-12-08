#!/bin/sh
# Runs once, when the MySQL volume is initialized (docker-entrypoint-initdb.d).
# Creates the extra databases next to $MYSQL_DATABASE and grants them to the app user.
set -eu
mysql --protocol=socket -uroot -p"$MYSQL_ROOT_PASSWORD" <<SQL
CREATE DATABASE atlas_dev;
CREATE DATABASE open_diocese_test;
GRANT ALL PRIVILEGES ON atlas_dev.* TO '$MYSQL_USER'@'%';
GRANT ALL PRIVILEGES ON open_diocese_test.* TO '$MYSQL_USER'@'%';
SQL
