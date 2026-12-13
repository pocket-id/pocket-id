import { keepSignedIn } from '#lib/stores/keep-signed-in-store.svelte.ts';
import userStore from '#lib/stores/user-store.ts';
import type { Passkey } from '#lib/types/passkey.type.ts';
import type { User } from '#lib/types/user.type.ts';
import { getAxiosErrorCode } from '#lib/utils/error-util.ts';
import {
	bufferToBase64URLString,
	type AuthenticationResponseJSON,
	type RegistrationResponseJSON
} from '@simplewebauthn/browser';
import APIService from './api-service';
import { pathSegment } from '#lib/utils/path-segment-util.ts';

class WebAuthnService extends APIService {
	getRegistrationOptions = async () => (await this.api.get(`/webauthn/register/start`)).data;

	// The extension results are the raw getClientExtensionResults() object, whose PRF outputs are ArrayBuffers that JSON would turn into {}
	// They're encoded as base64url like PublicKeyCredential.toJSON() does, because Firefox on macOS returns PRF results even when none were requested
	finishRegistration = async (body: RegistrationResponseJSON) =>
		(
			await this.api.post(
				`/webauthn/register/finish`,
				JSON.stringify(body, (_, value) =>
					value instanceof ArrayBuffer ? bufferToBase64URLString(value) : value
				),
				{ headers: { 'Content-Type': 'application/json' } }
			)
		).data as Passkey;

	getLoginOptions = async () => (await this.api.get(`/webauthn/login/start`)).data;

	finishLogin = async (body: AuthenticationResponseJSON) =>
		(
			await this.api.post(`/webauthn/login/finish`, body, {
				params: { remember: keepSignedIn.current }
			})
		).data as User;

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
	};
}

export default WebAuthnService;
