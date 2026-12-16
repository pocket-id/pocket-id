import { beforeEach, describe, expect, it, vi } from 'vite-plus/test';
import {
	startRegistration,
	WebAuthnError,
	type PublicKeyCredentialCreationOptionsJSON,
	type RegistrationResponseJSON
} from '@simplewebauthn/browser';
import { startPasskeyRegistration } from './passkey-registration-util.ts';

vi.mock('@simplewebauthn/browser', async (importOriginal) => {
	const actual = await importOriginal<typeof import('@simplewebauthn/browser')>();
	return { ...actual, startRegistration: vi.fn() };
});

const mockedStartRegistration = vi.mocked(startRegistration);

const registrationResponse: RegistrationResponseJSON = {
	id: 'credential-id',
	rawId: 'credential-id',
	response: {
		attestationObject: 'attestation-object',
		clientDataJSON: 'client-data-json'
	},
	clientExtensionResults: {},
	type: 'public-key'
};

function registrationOptions(
	extensions?: PublicKeyCredentialCreationOptionsJSON['extensions']
): PublicKeyCredentialCreationOptionsJSON {
	return {
		rp: { id: 'example.com', name: 'Pocket ID' },
		user: { id: 'user-id', name: 'user', displayName: 'User' },
		challenge: 'challenge',
		pubKeyCredParams: [{ type: 'public-key', alg: -7 }],
		extensions
	};
}

// SimpleWebAuthn wraps the browser's UnknownError in a WebAuthnError with the authenticator general error code
function unknownError() {
	return new WebAuthnError({
		message:
			'The authenticator was unable to process the specified options, or could not create a new credential',
		code: 'ERROR_AUTHENTICATOR_GENERAL_ERROR',
		cause: new DOMException('The operation failed for an unknown transient reason', 'UnknownError')
	});
}

describe('startPasskeyRegistration', () => {
	beforeEach(() => {
		mockedStartRegistration.mockReset();
	});

	it('returns the registration response without retrying when creation succeeds', async () => {
		mockedStartRegistration.mockResolvedValueOnce(registrationResponse);

		await expect(
			startPasskeyRegistration(registrationOptions({ prf: {}, credProps: true }))
		).resolves.toBe(registrationResponse);
		expect(mockedStartRegistration).toHaveBeenCalledTimes(1);
	});

	it('retries without the empty PRF input when creation fails with UnknownError', async () => {
		mockedStartRegistration.mockRejectedValueOnce(unknownError());
		mockedStartRegistration.mockResolvedValueOnce(registrationResponse);
		const options = registrationOptions({ prf: {}, credProps: true });

		await expect(startPasskeyRegistration(options)).resolves.toBe(registrationResponse);

		expect(mockedStartRegistration).toHaveBeenCalledTimes(2);
		const retryOptions = mockedStartRegistration.mock.calls[1][0].optionsJSON;
		expect(retryOptions.extensions).not.toHaveProperty('prf');
		expect(retryOptions.extensions).toEqual({ credProps: true });
		expect(options.extensions).toEqual({ prf: {}, credProps: true });
	});

	it('does not retry when PRF was not requested', async () => {
		const error = unknownError();
		mockedStartRegistration.mockRejectedValueOnce(error);

		await expect(startPasskeyRegistration(registrationOptions({ credProps: true }))).rejects.toBe(
			error
		);
		expect(mockedStartRegistration).toHaveBeenCalledTimes(1);
	});

	it('does not retry when PRF was requested with an eval input', async () => {
		const error = unknownError();
		mockedStartRegistration.mockRejectedValueOnce(error);
		const options = registrationOptions({
			prf: { eval: { first: new Uint8Array([1, 2, 3]) } }
		});

		await expect(startPasskeyRegistration(options)).rejects.toBe(error);
		expect(mockedStartRegistration).toHaveBeenCalledTimes(1);
	});

	it('does not retry errors other than UnknownError', async () => {
		const error = new WebAuthnError({
			message: 'The operation either timed out or was not allowed',
			code: 'ERROR_PASSTHROUGH_SEE_CAUSE_PROPERTY',
			cause: new DOMException(
				'The operation either timed out or was not allowed',
				'NotAllowedError'
			)
		});
		mockedStartRegistration.mockRejectedValueOnce(error);

		await expect(startPasskeyRegistration(registrationOptions({ prf: {} }))).rejects.toBe(error);
		expect(mockedStartRegistration).toHaveBeenCalledTimes(1);
	});
});
