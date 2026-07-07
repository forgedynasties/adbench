package main

import (
	"context"
	"fmt"
	"os"

	"github.com/cd4li/adbench/internal/adb"
	"github.com/cd4li/adbench/internal/config"
	"github.com/cd4li/adbench/internal/report"
	"github.com/cd4li/adbench/internal/runner"
	"github.com/cd4li/adbench/internal/store"
	"github.com/spf13/cobra"
)

func newRunCmd() *cobra.Command {
	var (
		suitePath   string
		dbPath      string
		buildID     string
		concurrency int
		htmlPath    string
		asJSON      bool
		allowRisk   bool
	)
	cmd := &cobra.Command{
		Use:   "run",
		Short: "Run a test suite across all matching devices",
		RunE: func(cmd *cobra.Command, _ []string) error {
			suite, err := config.Load(suitePath)
			if err != nil {
				return err
			}
			if allowRisk {
				suite.AllowConnectivityRisk = true
			}
			client, err := adb.New()
			if err != nil {
				return err
			}
			st, err := store.Open(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()

			r := runner.New(client, st, concurrency)
			ctx := context.Background()

			fmt.Fprintf(cmd.ErrOrStderr(), "running suite %q...\n", suite.Name)
			summary, err := r.Run(ctx, suite, buildID)
			if err != nil {
				return err
			}
			if len(summary.Devices) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "no matching devices")
				return nil
			}

			// Load the just-written runs back for rendering.
			var runs []store.RunView
			build := buildID
			for _, dr := range summary.Devices {
				if dr.RunID == 0 {
					continue
				}
				rv, err := st.GetRun(dr.RunID)
				if err != nil {
					return err
				}
				runs = append(runs, *rv)
				if build == "" {
					build = dr.BuildID
				}
			}

			if asJSON {
				if err := report.JSON(cmd.OutOrStdout(), runs); err != nil {
					return err
				}
			} else {
				if err := report.Table(cmd.OutOrStdout(), build, runs); err != nil {
					return err
				}
			}
			if htmlPath != "" {
				if err := writeHTML(htmlPath, build, runs); err != nil {
					return err
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "wrote HTML report: %s\n", htmlPath)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&suitePath, "suite", "s", "", "path to YAML suite (required)")
	cmd.Flags().StringVar(&dbPath, "db", "adbench.db", "path to results database")
	cmd.Flags().StringVar(&buildID, "build", "", "override build id (default: device ro.build.id)")
	cmd.Flags().IntVarP(&concurrency, "concurrency", "c", 0, "max devices tested at once (0 = unbounded)")
	cmd.Flags().StringVar(&htmlPath, "html", "", "also write an HTML report to this path")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON instead of a table")
	cmd.Flags().BoolVar(&allowRisk, "allow-connectivity-risk", false,
		"allow monkey to fuzz connectivity settings on wireless devices (can sever adb; USB recommended)")
	_ = cmd.MarkFlagRequired("suite")
	return cmd
}

func writeHTML(path, build string, runs []store.RunView) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return report.HTML(f, build, runs)
}
