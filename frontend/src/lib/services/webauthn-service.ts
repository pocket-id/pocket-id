import { keepSignedIn } from '#lib/stores/keep-signed-in-store.svelte.ts';
import appConfigStore from '#lib/stores/application-configuration-store.ts';
import userStore from '#lib/stores/user-store.ts';
import type { ListRequestOptions, Paginated } from '#lib/types/list-request.type.ts';
import type { Passkey, PasskeyMigration } from '#lib/types/passkey.type.ts';
import type { User } from '#lib/types/user.type.ts';
import { getAxiosErrorCode, PreviousDomainPasskeyError } from '#lib/utils/error-util.ts';
import { asksPreviousDomainFirst, rememberPasskeyDomain } from '#lib/utils/passkey-domain-util.ts';
import {
	browserSupportsWebAuthn,
	bufferToBase64URLString,
	startAuthentication,
	startRegistration,
	WebAuthnError,
	type AuthenticationResponseJSON,
	type PublicKeyCredentialCreationOptionsJSON
} from '@simplewebauthn/browser';
import { get } from 'svelte/store';
import APIService from './api-service';
import { pathSegment } from '#lib/utils/path-segment-util.ts';

class WebAuthnService extends APIService {
	private askedPreviousDomain = false;

	// Runs the registration ceremony in the browser and returns the passkey the server stored
	// A passkey of the previous domain that it takes the place of is passed as replaces
	createCredential = async (replaces?: string) => {
		const options: PublicKeyCredentialCreationOptionsJSON = (
			await this.api.get(`/webauthn/register/start`)
		).data;

		// Firefox on Windows rejects a PRF request without an eval before it shows a prompt, so the passkey is created without PRF there (https://bugzilla.mozilla.org/show_bug.cgi?id=2106402)
		const response = await startRegistration({ optionsJSON: options }).catch((e) => {
			if (!(e instanceof WebAuthnError) || e.code !== 'ERROR_AUTHENTICATOR_GENERAL_ERROR') throw e;
			delete options.extensions?.prf;
			return startRegistration({ optionsJSON: options });
		});

		// The extension results are the raw getClientExtensionResults() object, whose PRF outputs are ArrayBuffers that JSON would turn into {}
		// They're encoded as base64url like PublicKeyCredential.toJSON() does, because Firefox on macOS returns PRF results even when none were requested
		const { data } = await this.api.post<Passkey>(
			`/webauthn/register/finish`,
			JSON.stringify(response, (_, value) =>
				value instanceof ArrayBuffer ? bufferToBase64URLString(value) : value
			),
			{ headers: { 'Content-Type': 'application/json' }, params: { replaces } }
		);
		rememberPasskeyDomain(true);
		return data;
	};

	// Asks the browser for a passkey, and with otherDomain for one of the domain it wasn't asked for first while Pocket ID moves to a new one
	requestPasskey = async (otherDomain = false) => {
		const { previousPasskeyDomain } = get(appConfigStore);
		this.askedPreviousDomain = !!previousPasskeyDomain && asksPreviousDomainFirst() !== otherDomain;

		const { data: optionsJSON } = await this.api.get(`/webauthn/login/start`, {
			params: { previous: this.askedPreviousDomain || undefined }
		});
		return startAuthentication({ optionsJSON }).catch((e) => {
			// Bitwarden's extension loses the type of its error, so the library can't recognize it and passes on a plain one
			const refused =
				e instanceof WebAuthnError ? e.code === 'ERROR_INVALID_RP_ID' : browserSupportsWebAuthn();
			if (this.askedPreviousDomain && refused) {
				throw new PreviousDomainPasskeyError(previousPasskeyDomain);
			}
			throw e;
		});
	};

	// The outdated passkey is the one that was used, if it belongs to the previous domain and should be replaced
	finishLogin = async (body: AuthenticationResponseJSON) => {
		const { data: user } = await this.api.post<User & { outdatedPasskeyId?: string }>(
			`/webauthn/login/finish`,
			body,
			{ params: { remember: keepSignedIn.current } }
		);
		rememberPasskeyDomain(!this.askedPreviousDomain);
		return user;
	};

	logout = async () => {
		await this.api.post(`/webauthn/logout`).catch((e) => {
			// A session that already ended is signed out anyway
			if (getAxiosErrorCode(e) !== 'not_signed_in') throw e;
		});
		userStore.clearUser();
	};

	listCredentials = async () => (await this.api.get(`/webauthn/credentials`)).data as Passkey[];

	removeCredential = async (id: string) => {
		await this.api.delete(`/webauthn/credentials/${pathSegment(id)}`);
	};

	updateCredentialName = async (id: string, name: string) => {
		await this.api.patch(`/webauthn/credentials/${pathSegment(id)}`, { name });
	};

	reauthenticate = async (body?: AuthenticationResponseJSON) => {
		await this.api.post('/webauthn/reauthenticate', body);
		if (body) rememberPasskeyDomain(!this.askedPreviousDomain);
	};

	getMigration = async () =>
		(await this.api.get<PasskeyMigration>('/admin/webauthn/migration')).data;

	markAppsUpdated = async () => {
		await this.api.patch('/admin/webauthn/migration', { appsUpdated: true });
	};

	listRemainingUsers = async (params: ListRequestOptions, signal: AbortSignal) =>
		(await this.api.get<Paginated<User>>('/admin/webauthn/migration/users', { params, signal }))
			.data;

	remindRemainingUsers = async () => {
		await this.api.post('/admin/webauthn/migration/reminders');
	};

	deleteOutdatedPasskeys = async () => {
		await this.api.delete('/admin/webauthn/outdated-passkeys');
	};
}

export default WebAuthnService;
