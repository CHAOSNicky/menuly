// Package dbcheck holds schema checks that run in CI against a migrated database.
package dbcheck

import (
	"context"
	"database/sql"
	"fmt"
)

// TenantRootTables are tenant tables keyed by their own id rather than a
// restaurant_id column (doc 05: restaurants uses id = app_current_restaurant()).
var TenantRootTables = []string{"restaurants"}

// Violation describes a tenant table without complete row-level security.
type Violation struct {
	Table  string
	Reason string
}

func (v Violation) String() string { return v.Table + ": " + v.Reason }

const rlsQuery = `
SELECT c.relname,
       c.relrowsecurity,
       c.relforcerowsecurity,
       EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid) AS has_policy
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = $1
  AND c.relkind IN ('r', 'p')
  AND (
        EXISTS (SELECT 1 FROM pg_attribute a
                WHERE a.attrelid = c.oid
                  AND a.attname = 'restaurant_id'
                  AND a.attnum > 0
                  AND NOT a.attisdropped)
     OR c.relname = ANY($2)
  )
ORDER BY c.relname`

// CheckRLS reports every tenant table in schema that does not have row-level
// security enabled, forced, and at least one policy. A tenant table is any
// table with a restaurant_id column, plus the tenant root tables.
func CheckRLS(ctx context.Context, db *sql.DB, schema string) ([]Violation, error) {
	rows, err := db.QueryContext(ctx, rlsQuery, schema, TenantRootTables)
	if err != nil {
		return nil, fmt.Errorf("query catalog: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []Violation
	for rows.Next() {
		var (
			table                        string
			enabled, forced, hasPolicies bool
		)
		if err := rows.Scan(&table, &enabled, &forced, &hasPolicies); err != nil {
			return nil, fmt.Errorf("scan catalog row: %w", err)
		}
		switch {
		case !enabled:
			out = append(out, Violation{table, "row level security is not enabled"})
		case !forced:
			out = append(out, Violation{table, "row level security is not forced"})
		case !hasPolicies:
			out = append(out, Violation{table, "no row level security policy"})
		}
	}
	return out, rows.Err()
}
