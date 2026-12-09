package cmds

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/lestrrat-go/jwx/v4/jwa"
	"github.com/spf13/cobra"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/bootstrap"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/instanceid"
	jwkutils "github.com/pocket-id/pocket-id/backend/internal/utils/jwk"
)

type keyRotateFlags struct {
	Alg                   string
	Crv                   string
	Yes                   bool
	ForcefullyAcquireLock bool
}

func init() {
	var flags keyRotateFlags

	keyRotateCmd := &cobra.Command{
		Use:   "key-rotate",
		Short: "Generates a new signing key and replaces the current one",
		RunE: func(cmd *cobra.Command, args []string) error {
			db, pg, err := bootstrap.NewDatabase(cmd.Context())
			if err != nil {
				return err
			}

			instanceID, err := instanceid.Load(cmd.Context(), db)
			if err != nil {
				return err
			}

			// Validate and confirm before taking the lease, which may terminate the running instances
			err = prepareKeyRotate(&flags)
			if err != nil {
				return err
			}

			// Every replica must be stopped, since each one loads the key at startup and would keep publishing and signing with the old one
			return withExclusiveAccess(cmd.Context(), pg, flags.ForcefullyAcquireLock, func(ctx context.Context) error {
				return keyRotate(ctx, flags, db, instanceID, &common.EnvConfig)
			})
		},
	}

	keyRotateCmd.Flags().StringVarP(&flags.Alg, "alg", "a", "RS256", "Key algorithm. Supported values: RS256, RS384, RS512, ES256, ES384, ES512, EdDSA")
	keyRotateCmd.Flags().StringVarP(&flags.Crv, "crv", "c", "", "Curve name when using EdDSA keys. Supported values: Ed25519")
	keyRotateCmd.Flags().BoolVarP(&flags.Yes, "yes", "y", false, "Do not prompt for confirmation")
	keyRotateCmd.Flags().BoolVarP(&flags.ForcefullyAcquireLock, "forcefully-acquire-lock", "", false, "Forcefully acquire exclusive access by terminating any running Pocket ID instance")

	rootCmd.AddCommand(keyRotateCmd)
}

// prepareKeyRotate validates and normalizes the flags and asks for confirmation
func prepareKeyRotate(flags *keyRotateFlags) error {
	// Validate the flags
	switch strings.ToUpper(flags.Alg) {
	case jwa.RS256().String(), jwa.RS384().String(), jwa.RS512().String(),
		jwa.ES256().String(), jwa.ES384().String(), jwa.ES512().String():
		// All good, but uppercase it for consistency
		flags.Alg = strings.ToUpper(flags.Alg)
	case strings.ToUpper(jwa.EdDSA().String()):
		// Ensure Crv is set and valid
		switch strings.ToUpper(flags.Crv) {
		case strings.ToUpper(jwa.Ed25519().String()):
			// All good, but ensure consistency in casing
			flags.Crv = jwa.Ed25519().String()
		case "":
			return errors.New("a curve name is required when algorithm is EdDSA")
		default:
			return errors.New("unsupported EdDSA curve; supported values: Ed25519")
		}
	case "":
		return errors.New("key algorithm is required")
	default:
		return errors.New("unsupported key algorithm; supported values: RS256, RS384, RS512, ES256, ES384, ES512, EdDSA")
	}

	return confirmRotation(flags.Yes, "WARNING: Rotating the private key will invalidate all existing tokens. Both pocket-id and all client applications will likely need to be restarted.", "Confirm")
}

// confirmRotation prints the warning and asks for confirmation, unless yes is set, and exits when it is declined
func confirmRotation(yes bool, warning string, prompt string) error {
	if yes {
		return nil
	}

	fmt.Println(warning)
	ok, err := promptForConfirmation(prompt)
	if err != nil {
		return err
	}
	if !ok {
		fmt.Println("Aborted")
		os.Exit(1)
	}
	return nil
}

// keyRotate replaces the signing key with a new one generated from the flags prepareKeyRotate validated
func keyRotate(ctx context.Context, flags keyRotateFlags, db *gorm.DB, instanceID string, envConfig *common.EnvConfigSchema) error {
	// Get the key provider
	keyProvider, err := jwkutils.GetKeyProvider(db, envConfig, instanceID)
	if err != nil {
		return fmt.Errorf("failed to get key provider: %w", err)
	}

	// Generate a new key
	key, err := jwkutils.GenerateKey(flags.Alg, flags.Crv)
	if err != nil {
		return fmt.Errorf("failed to generate key: %w", err)
	}

	// Save the key
	err = keyProvider.ReplaceKey(ctx, key)
	if err != nil {
		return fmt.Errorf("failed to store new key: %w", err)
	}

	fmt.Println("Key rotated successfully")
	fmt.Println("Start Pocket ID again to load the new key.")

	return nil
}
