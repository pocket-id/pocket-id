package webauthn

import (
	"context"
	"slices"
	"time"

	"github.com/go-webauthn/webauthn/metadata"
	"github.com/go-webauthn/webauthn/protocol"
	gowebauthn "github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
)

// minCertifications maps the attestation setting to the minimum FIDO certification, where an empty status accepts any verified authenticator
var minCertifications = map[string]metadata.AuthenticatorStatus{
	"verified": "",
	"l1":       metadata.FidoCertifiedL1,
	"l2":       metadata.FidoCertifiedL2,
	"l3":       metadata.FidoCertifiedL3,
}

// certificationRanks orders the FIDO certification levels, where the phased-out FIDO_CERTIFIED counts as level 1
var certificationRanks = map[metadata.AuthenticatorStatus]int{
	metadata.FidoCertified:       1,
	metadata.FidoCertifiedL1:     1,
	metadata.FidoCertifiedL1plus: 2,
	metadata.FidoCertifiedL2:     3,
	metadata.FidoCertifiedL2plus: 4,
	metadata.FidoCertifiedL3:     5,
	metadata.FidoCertifiedL3plus: 6,
}

// trustedAttestationTypes are the attestation types whose certificate proves the authenticator model, unlike self attestation which any key can produce
var trustedAttestationTypes = []string{
	string(metadata.BasicFull),
	string(metadata.AttCA),
	string(metadata.AnonCA),
}

// hardwareRootedFormats are the attestation formats that go-webauthn always chains to the vendor's hardware roots, Google's for Android and Apple's for Apple devices
var hardwareRootedFormats = []string{
	string(protocol.AttestationFormatAndroidKey),
	string(protocol.AttestationFormatApple),
}

// unsignedModelFormats are the attestation formats that don't prove the AAGUID, so a key could claim any model that shares its vendor's roots
// U2F doesn't sign the AAGUID, and a compound attestation may consist of U2F statements only
var unsignedModelFormats = []string{
	string(protocol.AttestationFormatFIDOUniversalSecondFactor),
	string(protocol.AttestationFormatCompound),
}

func requiredAttestation(dbConfig *appconfig.AppConfigModel) (minCertification metadata.AuthenticatorStatus, required bool) {
	minCertification, required = minCertifications[dbConfig.WebauthnAttestation.String()]
	return minCertification, required
}

// verifyAttestation proves the authenticator's make and model through the FIDO Metadata Service and checks its certification level
// Android and Apple devices that the Metadata Service doesn't list are accepted on their hardware attestation alone while no certification level is required
func (s *Service) verifyAttestation(ctx context.Context, provider metadata.Provider, credential *gowebauthn.Credential, minCertification metadata.AuthenticatorStatus) error {
	// Synced passkeys send no attestation at all, so they end up here too
	if !slices.Contains(trustedAttestationTypes, credential.AttestationType) {
		return apperror.PasskeyAttestationRequired()
	}
	if slices.Contains(unsignedModelFormats, credential.AttestationFormat) {
		return apperror.AuthenticatorNotCertified(nil)
	}

	// Look up the authenticator model, which the Metadata Service lists with its trusted roots and certification history
	aaguid, err := uuid.FromBytes(credential.Authenticator.AAGUID)
	if err != nil {
		return apperror.AuthenticatorNotCertified(err)
	}
	entry, err := provider.GetEntry(ctx, aaguid)
	if err != nil {
		return apperror.AuthenticatorNotCertified(err)
	}

	// The attestation of an unlisted Android or Apple device was already chained to its vendor's hardware roots when the credential was created
	// That proves a genuine device but no certified model, so it can't meet a certification level
	if entry == nil && minCertification == "" && slices.Contains(hardwareRootedFormats, credential.AttestationFormat) {
		return nil
	}

	// Verify the attestation certificate against the roots FIDO publishes for this AAGUID, which also rejects models with a revoked or compromised status
	err = credential.Verify(provider, s.webAuthn.Config.Attestation, s.webAuthn.Config.Signature)
	if err != nil {
		return apperror.AuthenticatorNotCertified(withDevInfo(err))
	}
	if minCertification == "" {
		return nil
	}

	// Compare the highest certification in effect today with the required one, because FIDO lists earlier levels and announces upcoming ones in the same history
	for _, report := range metadata.EffectiveStatusReports(entry.StatusReports, time.Now()) {
		if certificationRanks[report.Status] >= certificationRanks[minCertification] {
			return nil
		}
	}
	return apperror.AuthenticatorNotCertified(nil)
}
