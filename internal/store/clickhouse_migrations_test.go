package store_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// clickhouseStatements reads db/clickhouse/*.sql the way
// scripts/clickhouse_migrate.py applies them: comment lines dropped, then split
// on ';'.
func clickhouseStatements(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("../../db/clickhouse/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("no ClickHouse migrations found: %v", err)
	}
	sort.Strings(files)
	var out []string
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var kept []string
		for _, line := range strings.Split(string(raw), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "--") {
				kept = append(kept, line)
			}
		}
		for _, statement := range strings.Split(strings.Join(kept, "\n"), ";") {
			if s := strings.TrimSpace(statement); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

var (
	createTable = regexp.MustCompile(`(?s)^CREATE TABLE IF NOT EXISTS (\w+)\s*\((.*?)\)\s*ENGINE`)
	columnLine  = regexp.MustCompile(`^\s*(\w+)\s+[A-Z]`)
	addColumn   = regexp.MustCompile(`ALTER TABLE (\w+) ADD COLUMN IF NOT EXISTS (\w+)`)
	zstdColumn  = regexp.MustCompile(`MODIFY COLUMN (\w+) CODEC\(ZSTD\(1\)\)`)
	alterTable  = regexp.MustCompile(`^ALTER TABLE (\w+)`)
)

// Every column of the per-message tables and the server log is ZSTD(1)
// compressed (migration 015; storage-lab.md measured -31% against LZ4). A
// column added later without a codec would silently go back to LZ4, so this
// fails until the migration that adds it also sets the codec.
func TestEveryPerMessageColumnIsZstdCompressed(t *testing.T) {
	tables := map[string]bool{"messages": true, "message_events": true, "server_log": true,
		"email_events": true}
	columns := map[string]map[string]bool{}
	zstd := map[string]map[string]bool{}
	for table := range tables {
		columns[table], zstd[table] = map[string]bool{}, map[string]bool{}
	}
	for _, statement := range clickhouseStatements(t) {
		if m := createTable.FindStringSubmatch(statement); m != nil && tables[m[1]] {
			for _, line := range strings.Split(m[2], "\n") {
				if c := columnLine.FindStringSubmatch(line); c != nil {
					columns[m[1]][c[1]] = true
					if strings.Contains(line, "CODEC(ZSTD") {
						zstd[m[1]][c[1]] = true
					}
				}
			}
		}
		for _, m := range addColumn.FindAllStringSubmatch(statement, -1) {
			if tables[m[1]] {
				columns[m[1]][m[2]] = true
			}
		}
		if m := alterTable.FindStringSubmatch(statement); m != nil && tables[m[1]] {
			for _, c := range zstdColumn.FindAllStringSubmatch(statement, -1) {
				zstd[m[1]][c[1]] = true
			}
		}
	}
	for table := range tables {
		if len(columns[table]) == 0 {
			t.Fatalf("%s: no columns parsed; has the DDL's shape changed?", table)
		}
		for column := range columns[table] {
			if !zstd[table][column] {
				t.Errorf("%s.%s has no ZSTD codec: add MODIFY COLUMN %s CODEC(ZSTD(1))", table, column, column)
			}
		}
	}
}

// The migrations run on every deploy, so every statement must be safe to run
// again.
func TestClickHouseMigrationsAreIdempotent(t *testing.T) {
	for _, statement := range clickhouseStatements(t) {
		upper := strings.ToUpper(statement)
		switch {
		case strings.HasPrefix(upper, "CREATE") && !strings.Contains(upper, "IF NOT EXISTS"):
			t.Errorf("CREATE without IF NOT EXISTS:\n%s", statement)
		case strings.Contains(upper, "ADD COLUMN") && !strings.Contains(upper, "ADD COLUMN IF NOT EXISTS"):
			t.Errorf("ADD COLUMN without IF NOT EXISTS:\n%s", statement)
		case strings.Contains(upper, "ADD INDEX") && !strings.Contains(upper, "ADD INDEX IF NOT EXISTS"):
			t.Errorf("ADD INDEX without IF NOT EXISTS:\n%s", statement)
		case strings.Contains(upper, "DROP ") && !strings.Contains(upper, "IF EXISTS"):
			t.Errorf("DROP without IF EXISTS:\n%s", statement)
		}
	}
}
