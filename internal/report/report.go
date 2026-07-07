// Package report renders stored runs as terminal tables, JSON, and HTML, and
// computes build-over-build regression diffs.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"text/tabwriter"

	"github.com/cd4li/adbench/internal/store"
)

// Table renders one build's runs as a terminal table.
func Table(w io.Writer, buildID string, runs []store.RunView) error {
	fmt.Fprintf(w, "Build %s\n", buildID)
	if len(runs) == 0 {
		fmt.Fprintln(w, "  (no runs)")
		return nil
	}
	for _, r := range runs {
		fmt.Fprintf(w, "\n● %s  %s/%s  build=%s  status=%s\n",
			r.Serial, r.Product, r.Model, r.BuildID, r.Status)

		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "  TEST\tSTATUS\tMETRIC\tVALUE\tUNIT")
		for _, res := range r.Results {
			if res.Status != "pass" {
				fmt.Fprintf(tw, "  %s\t%s\t%s\t\t\n", res.Label, res.Status, truncate(res.Err, 48))
				continue
			}
			if len(res.Metrics) == 0 {
				fmt.Fprintf(tw, "  %s\t%s\t-\t\t\n", res.Label, res.Status)
				continue
			}
			for i, m := range res.Metrics {
				label, status := res.Label, res.Status
				if i > 0 {
					label, status = "", ""
				}
				fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\t%s\n", label, status, m.Name, fmtVal(m.Value), m.Unit)
			}
		}
		tw.Flush()

		if len(r.Crashes) > 0 {
			fmt.Fprintf(w, "  ⚠ %d crash(es):\n", len(r.Crashes))
			for _, c := range r.Crashes {
				fmt.Fprintf(w, "    - %s [%s] seed=%d\n", c.Package, c.Kind, c.Seed)
			}
		}
	}
	return nil
}

// JSON writes runs as indented JSON.
func JSON(w io.Writer, runs []store.RunView) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(runs)
}

func fmtVal(v float64) string {
	if v == float64(int64(v)) {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', 2, 64)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}
