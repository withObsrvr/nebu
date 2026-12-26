package main

import (
	"encoding/json"

	"github.com/spf13/cobra"
	"github.com/withObsrvr/nebu/internal/capabilityindex"
)

func newCapabilitiesCmd() *cobra.Command {
	var snapshotPath, pin, describeRelease, compatibleRelease, listKind, searchKind string
	root := &cobra.Command{
		Use:   "capabilities",
		Short: "Read published capability metadata offline",
	}
	root.PersistentFlags().StringVar(&snapshotPath, "snapshot", "", "explicit local metadata snapshot")
	root.PersistentFlags().StringVar(&pin, "snapshot-digest", "", "expected sha256:<hex> digest of the snapshot file")
	add := func(use, short string, args cobra.PositionalArgs, selectData func(capabilityindex.Snapshot, []string) (any, error)) *cobra.Command {
		cmd := &cobra.Command{
			Use: use, Short: short, Args: args,
			RunE: func(cmd *cobra.Command, args []string) error {
				snapshot, digest, err := capabilityindex.Load(snapshotPath, pin)
				if err != nil {
					return err
				}
				result, err := selectData(snapshot, args)
				if err != nil {
					return err
				}
				return json.NewEncoder(cmd.OutOrStdout()).Encode(struct {
					Version     int    `json:"snapshot_version"`
					Release     string `json:"snapshot_release"`
					Digest      string `json:"snapshot_digest"`
					Publisher   string `json:"publisher"`
					GeneratedAt string `json:"generated_at"`
					Result      any    `json:"result"`
				}{snapshot.Version, snapshot.Release, digest, snapshot.Publisher, snapshot.GeneratedAt.UTC().Format("2006-01-02T15:04:05Z"), result})
			},
		}
		root.AddCommand(cmd)
		return cmd
	}
	add("list", "List versioned capability entries", cobra.NoArgs, func(s capabilityindex.Snapshot, _ []string) (any, error) {
		return s.Search("", listKind), nil
	}).Flags().StringVar(&listKind, "kind", "", "filter by exact manifest kind")
	add("search QUERY", "Search names, descriptions and capabilities", cobra.ExactArgs(1), func(s capabilityindex.Snapshot, args []string) (any, error) {
		return s.Search(args[0], searchKind), nil
	}).Flags().StringVar(&searchKind, "kind", "", "filter by exact manifest kind")
	add("describe ID", "Read a published processor manifest", cobra.ExactArgs(1), func(s capabilityindex.Snapshot, args []string) (any, error) {
		return s.Find(args[0], describeRelease)
	}).Flags().StringVar(&describeRelease, "release", "", "select an exact release")
	add("schema ID", "Read a published schema and digest", cobra.ExactArgs(1), func(s capabilityindex.Snapshot, args []string) (any, error) {
		return s.Schema(args[0])
	})
	add("compatible ID", "Find declared downstream port matches", cobra.ExactArgs(1), func(s capabilityindex.Snapshot, args []string) (any, error) {
		producer, err := s.Find(args[0], compatibleRelease)
		if err != nil {
			return nil, err
		}
		return struct {
			Basis      string                  `json:"basis"`
			Candidates []capabilityindex.Entry `json:"candidates"`
		}{"declared schema, digest when available, transport and framing; runtime requirements unverified", s.Consumers(producer)}, nil
	}).Flags().StringVar(&compatibleRelease, "release", "", "select an exact producer release")
	return root
}
