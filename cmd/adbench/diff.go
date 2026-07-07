package main

import (
	"encoding/json"

	"github.com/cd4li/adbench/internal/report"
	"github.com/cd4li/adbench/internal/store"
	"github.com/spf13/cobra"
)

func newDiffCmd() *cobra.Command {
	var (
		dbPath    string
		threshold float64
		asJSON    bool
	)
	cmd := &cobra.Command{
		Use:   "diff <baseline-build> <candidate-build>",
		Short: "Compare two builds and flag performance regressions and new crashes",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			baseline, candidate := args[0], args[1]
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()

			baseMetrics, err := st.MetricsForBuild(baseline)
			if err != nil {
				return err
			}
			candMetrics, err := st.MetricsForBuild(candidate)
			if err != nil {
				return err
			}
			baseRuns, err := st.LatestRunsForBuild(baseline)
			if err != nil {
				return err
			}
			candRuns, err := st.LatestRunsForBuild(candidate)
			if err != nil {
				return err
			}

			d := report.ComputeDiff(baseline, candidate, baseMetrics, candMetrics, baseRuns, candRuns, threshold)
			if asJSON {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(d)
			}
			report.RenderDiff(cmd.OutOrStdout(), d)
			return nil
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "adbench.db", "path to results database")
	cmd.Flags().Float64VarP(&threshold, "threshold", "t", 15, "regression threshold in percent")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of a table")
	return cmd
}
