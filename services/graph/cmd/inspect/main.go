//go:build relate

// inspect opens a Relate directory store and runs Cypher against it (use scripts/inspect.sh, which works on a copy).
//
//	inspect <store-dir> ["<cypher>"]
//
// With no query it prints node and relationship counts by type.
package main

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	relate "github.com/relatedb/relate/clients/go"
)

const summaryNodes = "MATCH (n) UNWIND labels(n) AS label RETURN label, count(*) AS nodes ORDER BY nodes DESC"
const summaryRels = "MATCH ()-[r]->() RETURN type(r) AS relationship, count(*) AS edges ORDER BY edges DESC"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: inspect <store-dir> [\"<cypher>\"]")
		os.Exit(2)
	}
	// scripts/inspect.sh passes a throwaway copy, so writes can never touch the committed store.
	db, err := relate.Open(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "open store:", err)
		os.Exit(1)
	}
	defer db.Close()
	conn, err := db.Connect()
	if err != nil {
		fmt.Fprintln(os.Stderr, "connect:", err)
		os.Exit(1)
	}
	defer conn.Close()

	queries := []string{summaryNodes, summaryRels}
	if len(os.Args) > 2 {
		queries = []string{strings.Join(os.Args[2:], " ")}
	}
	for _, q := range queries {
		if err := run(conn, q); err != nil {
			fmt.Fprintln(os.Stderr, "query:", err)
			os.Exit(1)
		}
	}
}

func run(conn *relate.Connection, cypher string) error {
	res, err := conn.Query(cypher)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, strings.Join(res.Columns, "\t"))
	for _, row := range res.Rows {
		cells := make([]string, len(row))
		for i, c := range row {
			cells[i] = fmt.Sprint(c)
		}
		fmt.Fprintln(w, strings.Join(cells, "\t"))
	}
	fmt.Fprintf(w, "(%d rows)\n\n", len(res.Rows))
	return w.Flush()
}
