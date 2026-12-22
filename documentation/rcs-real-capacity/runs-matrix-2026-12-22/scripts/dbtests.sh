#!/usr/bin/env bash
# DB-backed tests of the changed packages against the twin's test databases (migrated first), at 2 vCPU / 8 GB.
set -uo pipefail
export PATH="$HOME/.orbstack/bin:$HOME/sdk/go1.26.12/bin:$PATH"
R=/Users/mohdsaeedafri/All-Codes/SMS-BE; L=deploy/local; O=$R/documentation/rcs-real-capacity/runs-validate-2026-12-22; mkdir -p $O; cd $R
set -a; . $L/test.env; set +a
GOOSE=github.com/pressly/goose/v3/cmd/goose@v3.22.1
go run -tags 'no_clickhouse no_libsql no_mssql no_mysql no_sqlite3 no_vertica no_ydb' "$GOOSE" -dir db/migrations postgres "$TEST_DATABASE_ADMIN_URL" up > $O/dbtests.log 2>&1
CLICKHOUSE_HTTP=http://127.0.0.1:8123 CLICKHOUSE_USER=relay python3 scripts/clickhouse_migrate.py sms_test >> $O/dbtests.log 2>&1
go test -count=1 -p 2 -timeout 30m ./internal/store/... ./internal/sending/... ./internal/api/... ./internal/connector/... ./internal/domain/... ./cmd/control-api/... >> $O/dbtests.log 2>&1
echo "dbtests exit $?" >> $O/dbtests.log
