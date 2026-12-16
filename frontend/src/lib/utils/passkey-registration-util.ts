import {
	startRegistration,
	WebAuthnError,
	type PublicKeyCredentialCreationOptionsJSON,
	type RegistrationResponseJSON
} from '@simplewebauthn/browser';

// Starts the browser's passkey creation for the registration options the server returned
export async function startPasskeyRegistration(
	options: PublicKeyCredentialCreationOptionsJSON
): Promise<RegistrationResponseJSON> {
	try {
		return await startRegistration({ optionsJSON: options });
	} catch (e) {
		// Firefox on Windows rejects a bare PRF request before prompting, so the registration is retried once without it (https://bugzilla.mozilla.org/show_bug.cgi?id=2106402)
		if (!hasEmptyPRFInput(options) || !isUnknownError(e)) {
			throw e;
		}

		return await startRegistration({ optionsJSON: withoutPRFInput(options) });
	}
}

// Only the bare PRF support request (`prf: {}`) triggers the Firefox failure, and dropping an eval would change what the server asked the authenticator for
function hasEmptyPRFInput(options: PublicKeyCredentialCreationOptionsJSON): boolean {
	const prf = options.extensions?.prf;
	if (!prf) {
		return false;
	}

	return prf.eval === undefined && prf.evalByCredential === undefined;
}

// The retry must not mutate the options the caller still holds
function withoutPRFInput(
	options: PublicKeyCredentialCreationOptionsJSON
): PublicKeyCredentialCreationOptionsJSON {
	const extensions = { ...options.extensions };
	delete extensions.prf;
	return { ...options, extensions };
}

// SimpleWebAuthn wraps the browser's UnknownError, the rejection Firefox produces for this, in a WebAuthnError with the authenticator general error code
function isUnknownError(e: unknown): boolean {
	return (
		e instanceof WebAuthnError &&
		e.code === 'ERROR_AUTHENTICATOR_GENERAL_ERROR' &&
		e.cause instanceof Error &&
		e.cause.name === 'UnknownError'
	);
}
