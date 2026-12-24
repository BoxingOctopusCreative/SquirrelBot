//go:build e2e

package e2e_test

import (
	"context"
	"os"
	"regexp"
	"testing"
)

var (
	guideSchema = regexp.MustCompile(`(?s)schema\(\[\n(.*?)\n\s*\]\)`)
	guideTable  = regexp.MustCompile("\\['`(\\w+)`', '`([\\w, ]+)`',")
	guideSQL    = regexp.MustCompile("lang: 'sql',\\s*code: `([^`]*)`")
)

// TestDatabaseGuide checks the Database page of the Developer Guide against the real
// schema: every table is listed with its primary key, and every query runs.
func TestDatabaseGuide(t *testing.T) {
	page, err := os.ReadFile("../web/src/lib/developerDatabase.ts")
	if err != nil {
		t.Fatal(err)
	}
	want, err := stack.PrimaryKeys(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, block := range guideSchema.FindAllStringSubmatch(string(page), -1) {
		for _, row := range guideTable.FindAllStringSubmatch(block[1], -1) {
			table, key := row[1], row[2]
			listed[table] = true
			if want[table] != key {
				t.Errorf("%s: the guide says the primary key is %q, the database says %q", table, key, want[table])
			}
		}
	}
	for table := range want {
		if !listed[table] {
			t.Errorf("%s is missing from the Database page in web/src/lib/developerDatabase.ts", table)
		}
	}
	queries := guideSQL.FindAllStringSubmatch(string(page), -1)
	if len(queries) == 0 {
		t.Error("no queries found on the Database page")
	}
	for _, query := range queries {
		if err := stack.TrySQL(context.Background(), query[1]); err != nil {
			t.Errorf("%v in:\n%s", err, query[1])
		}
	}
}
