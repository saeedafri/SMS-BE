#!/bin/sh
# First start of an empty volume only: the roles and databases the deploy
# expects. sms_migrator owns the tables and bypasses RLS (SECURITY DEFINER
# signup and test fixtures need it); sms_app is subject to RLS.
set -e
psql -v ON_ERROR_STOP=1 -U postgres <<SQL
CREATE ROLE sms_migrator LOGIN BYPASSRLS PASSWORD '$SMS_MIGRATOR_PASSWORD';
CREATE ROLE sms_app LOGIN PASSWORD '$SMS_APP_PASSWORD';
CREATE DATABASE sms OWNER sms_migrator;
CREATE DATABASE sms_test OWNER sms_migrator;
SQL
for db in sms sms_test; do
  psql -v ON_ERROR_STOP=1 -U postgres -d "$db" \
    -c 'CREATE EXTENSION IF NOT EXISTS pgcrypto' -c 'CREATE EXTENSION IF NOT EXISTS citext'
done
