package main

import (
	"fmt"

	"github.com/cd4li/adbench/internal/report"
	"github.com/cd4li/adbench/internal/store"
	"github.com/spf13/cobra"
)

func newReportCmd() *cobra.Command {
	var (
		dbPath   string
		buildID  string
		htmlPath string
		asJSON   bool
	)
	cmd := &cobra.Command{
		Use:   "report",
		Short: "Render stored results for a build (defaults to the latest build)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()

			build := buildID
			if build == "" {
				builds, err := st.ListBuilds()
				if err != nil {
					return err
				}
				if len(builds) == 0 {
					fmt.Fprintln(cmd.OutOrStdout(), "no builds in database")
					return nil
				}
				build = builds[0]
			}

			runs, err := st.LatestRunsForBuild(build)
			if err != nil {
				return err
			}
			if asJSON {
				return report.JSON(cmd.OutOrStdout(), runs)
			}
			if htmlPath != "" {
				if err := writeHTML(htmlPath, build, runs); err != nil {
					return err
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "wrote HTML report: %s\n", htmlPath)
				return nil
			}
			return report.Table(cmd.OutOrStdout(), build, runs)
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "adbench.db", "path to results database")
	cmd.Flags().StringVar(&buildID, "build", "", "build id to report (default: latest)")
	cmd.Flags().StringVar(&htmlPath, "html", "", "write an HTML report to this path")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of a table")
	return cmd
}
