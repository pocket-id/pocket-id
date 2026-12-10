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
	SessionKey            bool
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
			// The session key is always a symmetric HS256 key whose replaced key is never kept, so the signing key flags don't apply to it
			if flags.SessionKey && (cmd.Flags().Changed("alg") || cmd.Flags().Changed("crv") || flags.DiscardOldKeys) {
				return errors.New("the --alg, --crv and --discard-old-keys flags cannot be used together with --session-key")
			}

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
	keyRotateCmd.Flags().BoolVar(&flags.DiscardOldKeys, "discard-old-keys", false, "Discard the replaced keys instead of keeping them for verification until the next rotation, for example after a key leaked or when the stored keys can no longer be read")
	keyRotateCmd.Flags().BoolVar(&flags.SessionKey, "session-key", false, "Rotate the key that internal tokens (e.g. the known-browser cookie) are signed with instead of the token signing key")
	keyRotateCmd.Flags().BoolVarP(&flags.Yes, "yes", "y", false, "Do not prompt for confirmation")
	keyRotateCmd.Flags().BoolVarP(&flags.ForcefullyAcquireLock, "forcefully-acquire-lock", "", false, "Forcefully acquire exclusive access by terminating any running Pocket ID instance")

	rootCmd.AddCommand(keyRotateCmd)
}

// prepareKeyRotate validates and normalizes the flags and asks for confirmation
func prepareKeyRotate(flags *keyRotateFlags) error {
	// The session key is a separate key, generated with a fixed algorithm, so only the confirmation applies to it
	if flags.SessionKey {
		return confirmRotation(flags.Yes, "WARNING: Rotating the session key makes every browser unknown again, so users get a new sign-in notification the next time they sign in. Sessions and tokens issued to client applications are not affected.", "Confirm")
	}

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
		return confirmRotation(flags.Yes, "WARNING: Rotating replaces every signing key and discards the replaced ones, so every token signed before the rotation stops working right away.", "Confirm")
	}
	return confirmRotation(flags.Yes, "WARNING: Rotating replaces every signing key. Tokens signed with the replaced keys stay valid until the next rotation, or until you rotate with --discard-old-keys, for example after a key leaked. Changing the algorithm removes the replaced default key from the JWKS, so apps that verify tokens themselves reject tokens signed before the rotation.", "Confirm")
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

// keyRotate replaces the signing keys, or the session key, with new ones generated from the flags prepareKeyRotate validated
func keyRotate(ctx context.Context, flags keyRotateFlags, db *gorm.DB, instanceID string, envConfig *common.EnvConfigSchema) error {
	// The session key is a separate key, generated with a fixed algorithm, so it's rotated on its own
	if flags.SessionKey {
		return sessionKeyRotate(ctx, db, instanceID, envConfig)
	}

	err := signingkey.Rotate(ctx, db, envConfig, instanceID, flags.Alg, flags.Crv, flags.DiscardOldKeys)
	if err != nil {
		return err
	}

	fmt.Println("Keys rotated successfully")
	fmt.Println("Start Pocket ID again to load the new keys.")

	return nil
}

func sessionKeyRotate(ctx context.Context, db *gorm.DB, instanceID string, envConfig *common.EnvConfigSchema) error {
	// Get the key provider for the session key
	keyProvider, err := jwkutils.GetSessionKeyProvider(db, envConfig, instanceID)
	if err != nil {
		return fmt.Errorf("failed to get session key provider: %w", err)
	}

	// Generate a new key
	key, err := jwkutils.GenerateSessionKey()
	if err != nil {
		return fmt.Errorf("failed to generate session key: %w", err)
	}

	// Save the key
	err = keyProvider.ReplaceKey(ctx, key)
	if err != nil {
		return fmt.Errorf("failed to store new session key: %w", err)
	}

	fmt.Println("Session key rotated successfully")
	fmt.Println("Start Pocket ID again to load the new key.")

	return nil
}
