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
	"github.com/pocket-id/pocket-id/backend/internal/signingkey"
	jwkutils "github.com/pocket-id/pocket-id/backend/internal/utils/jwk"
)

type keyRotateFlags struct {
	Alg                   string
	Crv                   string
	DiscardOldKeys        bool
	Yes                   bool
	ForcefullyAcquireLock bool
}

func init() {
	var flags keyRotateFlags

	keyRotateCmd := &cobra.Command{
		Use:   "key-rotate",
		Short: "Generates new signing keys and replaces the current ones",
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

	keyRotateCmd.Flags().StringVarP(&flags.Alg, "alg", "a", "RS256", "Algorithm of the default key, which signs for clients that ask for no algorithm. Supported values: RS256, RS384, RS512, PS256, ES256, ES384, ES512, EdDSA, ML-DSA-65, ML-DSA-87")
	keyRotateCmd.Flags().StringVarP(&flags.Crv, "crv", "c", "", "Curve name when using EdDSA keys. Supported values: Ed25519")
	keyRotateCmd.Flags().BoolVar(&flags.DiscardOldKeys, "discard-old-keys", false, "Discard the replaced keys instead of keeping them for verification until the next rotation, and also replace the secret of internal tokens such as the access tokens of Pocket ID's own API, for example after a key leaked or when the stored keys can no longer be read")
	keyRotateCmd.Flags().BoolVarP(&flags.Yes, "yes", "y", false, "Do not prompt for confirmation")
	keyRotateCmd.Flags().BoolVarP(&flags.ForcefullyAcquireLock, "forcefully-acquire-lock", "", false, "Forcefully acquire exclusive access by terminating any running Pocket ID instance")

	rootCmd.AddCommand(keyRotateCmd)
}

// prepareKeyRotate validates and normalizes the flags and asks for confirmation
func prepareKeyRotate(flags *keyRotateFlags) error {
	// Validate the flags
	switch strings.ToUpper(flags.Alg) {
	case jwa.RS256().String(), jwa.RS384().String(), jwa.RS512().String(), jwa.PS256().String(),
		jwa.ES256().String(), jwa.ES384().String(), jwa.ES512().String(), jwa.MLDSA65().String(), jwa.MLDSA87().String():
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
		return errors.New("unsupported key algorithm; supported values: RS256, RS384, RS512, PS256, ES256, ES384, ES512, EdDSA, ML-DSA-65, ML-DSA-87")
	}

	if flags.DiscardOldKeys {
		return confirmRotation(flags.Yes, "WARNING: Rotating replaces every signing key and the secret of internal tokens, and discards the replaced ones, so every token signed before the rotation stops working right away, including the access tokens of Pocket ID's own API. Every browser also becomes unknown again, so users get a new sign-in notification the next time they sign in.", "Confirm")
	}
	return confirmRotation(flags.Yes, "WARNING: Rotating replaces every signing key. Tokens signed with the replaced keys stay valid until the next rotation, or until you rotate with --discard-old-keys, for example after a key leaked. Changing the algorithm removes the replaced default key from the JWKS, so apps that verify tokens themselves reject tokens signed before the rotation.", "Confirm")
}

// confirmRotation prints the warning and asks for confirmation, unless yes is set, and exits when it is declined
func confirmRotation(yes bool, warning string, prompt string) error {
	// Without the embedded runtime nothing notices or stops the running replicas
	if !common.EnvConfig.HasEmbeddedFrancisRuntime() {
		fmt.Fprintln(os.Stderr, "WARNING: FRANCIS_RUNTIME_ADDRESS points to a standalone Francis runtime, so Pocket ID replicas will NOT be stopped for you, not even with --forcefully-acquire-lock. Stop every replica first, because a running one keeps using the replaced keys.")
	}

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

// keyRotate replaces the signing keys with new ones generated from the flags prepareKeyRotate validated, and the secret of internal tokens too when the old keys are discarded
func keyRotate(ctx context.Context, flags keyRotateFlags, db *gorm.DB, instanceID string, envConfig *common.EnvConfigSchema) error {
	err := signingkey.Rotate(ctx, db, envConfig, instanceID, flags.Alg, flags.Crv, flags.DiscardOldKeys)
	if err != nil {
		return err
	}

	// The secret keeps no previous version for verification, so replacing it invalidates every internal token at once, which only a discarding rotation may do
	// It is stored next to the signing keys, so a leak that calls for discarding them exposed it too
	if flags.DiscardOldKeys {
		keyProvider, err := jwkutils.GetSessionKeyProvider(db, envConfig, instanceID)
		if err != nil {
			return fmt.Errorf("failed to get the internal token secret provider: %w", err)
		}
		key, err := jwkutils.GenerateSessionKey()
		if err != nil {
			return fmt.Errorf("failed to generate the internal token secret: %w", err)
		}
		err = keyProvider.ReplaceKey(ctx, key)
		if err != nil {
			return fmt.Errorf("the signing keys were rotated, but storing the new internal token secret failed, so run the command again: %w", err)
		}
	}

	fmt.Println("Keys rotated successfully")
	fmt.Println("Start Pocket ID again to load the new keys.")

	return nil
}
