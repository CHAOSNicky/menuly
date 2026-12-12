// Command rlscheck fails when a tenant table lacks forced row-level security
// with a policy (doc 05 §2, doc 06 T2). It reads DATABASE_URL.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/chaosnicky/menuly/services/api/internal/dbcheck"
)

func main() {
	schema := flag.String("schema", "public", "schema to check")
	flag.Parse()

	if err := run(*schema); err != nil {
		fmt.Fprintln(os.Stderr, "rlscheck:", err)
		os.Exit(1)
	}
}

func run(schema string) error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return fmt.Errorf("DATABASE_URL is not set")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	violations, err := dbcheck.CheckRLS(ctx, db, schema)
	if err != nil {
		return err
	}
	if len(violations) > 0 {
		for _, v := range violations {
			fmt.Fprintln(os.Stderr, "  ", v)
		}
		return fmt.Errorf("%d tenant table(s) without complete row level security", len(violations))
	}
	fmt.Printf("rlscheck: schema %q OK\n", schema)
	return nil
}
