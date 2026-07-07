package main

import (
	"context"
	"encoding/json"
	"fmt"
	"text/tabwriter"

	"github.com/cd4li/adbench/internal/adb"
	"github.com/spf13/cobra"
)

func newDevicesCmd() *cobra.Command {
	var (
		asJSON bool
		enrich bool
	)
	cmd := &cobra.Command{
		Use:   "devices",
		Short: "List attached devices (parsed from `adb devices -l`)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := adb.New()
			if err != nil {
				return err
			}
			ctx := context.Background()
			devs, err := client.Devices(ctx)
			if err != nil {
				return err
			}
			if enrich {
				devs = client.Enrich(ctx, devs)
			}

			if asJSON {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(devs)
			}

			if len(devs) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "no devices attached")
				return nil
			}

			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "SERIAL\tSTATE\tPRODUCT\tMODEL\tTID\tBUILD_ID\tANDROID")
			for _, d := range devs {
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\t%s\t%s\n",
					d.Serial, d.State, dash(d.Product), dash(d.Model),
					d.TransportID, dash(d.BuildID), dash(d.AndroidVersion))
			}
			return w.Flush()
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "output as JSON")
	cmd.Flags().BoolVar(&enrich, "enrich", true, "read build id / android version from each device")
	return cmd
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
