package cmds

import (
	"archive/zip"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/pocket-id/pocket-id/backend/internal/backup"
	"github.com/pocket-id/pocket-id/backend/internal/bootstrap"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/instanceid"
)

func init() {
	var path string

	cmd := &cobra.Command{
		Use:   "francis-runtime-config",
		Short: "Writes the configuration file of a standalone Francis runtime that takes over the actor cluster of this deployment",
		Long:  "Writes the configuration file of a standalone Francis runtime that uses the database of Pocket ID and keys derived from its encryption key. Replicas whose FRANCIS_RUNTIME_ADDRESS points to that runtime join it without FRANCIS_HOST_PSK.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			// The cluster key is tied to the instance ID, which lives in the database
			db, _, err := bootstrap.NewDatabase(cmd.Context())
			if err != nil {
				return err
			}
			instanceID, err := instanceid.Load(cmd.Context(), db)
			if err != nil {
				return err
			}

			opts := bootstrap.NewActorsOpts{EnvConfig: &common.EnvConfig, InstanceID: instanceID}
			config, err := opts.StandaloneRuntimeConfig()
			if err != nil {
				return err
			}

			if path == "-" {
				_, err = os.Stdout.Write(config)
				return err
			}

			// The file holds the keys of the cluster and the database password
			return os.WriteFile(path, config, 0o600)
		},
	}

	cmd.Flags().StringVarP(&path, "path", "p", "-", "Path to write the configuration file to, or '-' to write to stdout")

	rootCmd.AddCommand(cmd)
}

// printRemoteActorDataNotice warns that the command does not cover the actor data, which a standalone Francis runtime owns rather than Pocket ID
// It goes to stderr so it stays visible when the archive itself is streamed to stdout
func printRemoteActorDataNotice(consequence string, remedy string) {
	fmt.Fprintf(os.Stderr, `WARNING: FRANCIS_RUNTIME_ADDRESS points to a standalone Francis runtime.
  %s.
  To cover all data, %s.

`, consequence, remedy)
}

// ensureNoActorsBackup rejects an archive that carries the actor data when a standalone Francis runtime owns it
// Such an archive comes from a deployment with an embedded runtime, and restoring only its Pocket ID half would leave the runtime holding actor state belonging to a different deployment
func ensureNoActorsBackup(zipReader *zip.Reader) error {
	for _, f := range zipReader.File {
		if f.Name == backup.ActorsBackupFileName {
			return fmt.Errorf("this archive contains the actor data (%s) but FRANCIS_RUNTIME_ADDRESS points to a standalone Francis runtime, which owns that data instead: restore it into a deployment with an embedded runtime, or load the actor data into the runtime with 'francis runtime restore'", backup.ActorsBackupFileName)
		}
	}

	return nil
}
