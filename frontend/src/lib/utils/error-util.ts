import { m } from '#lib/paraglide/messages.js';
import { browserSupportsWebAuthn, WebAuthnError } from '@simplewebauthn/browser';
import { isAxiosError } from 'axios';
import { toast } from 'svelte-sonner';

// An RFC 9457 problem details body as the API returns it for every failed request
interface ApiErrorResponse {
	detail?: unknown;
	code?: string;
	request_id?: string;
}

const codeMessages: Record<string, () => string> = {
	internal_error: () => m.an_unknown_error_occurred(),
	request_timeout: () => m.please_try_again(),
	rate_limited: () => m.please_try_again(),
	not_signed_in: () => m.please_try_to_sign_in_again(),
	reauthentication_required: () => m.please_try_to_sign_in_again(),
	sudo_required: () => m.sudo_description(),
	invalid_webauthn_session: () => m.passkey_request_expired(),
	invalid_webauthn_response: () => m.passkey_response_invalid(),
	webauthn_authentication_failed: () => m.passkey_verification_failed(),
	passkey_user_verification_required: () => m.passkey_user_verification_required(),
	synced_passkey_not_allowed: () => m.synced_passkeys_not_allowed(),
	authenticator_attachment_not_allowed: () => m.passkey_type_not_allowed(),
	passkey_attestation_required: () => m.passkey_attestation_required(),
	authenticator_not_certified: () => m.authenticator_not_certified(),
	attestation_unavailable: () => m.passkey_verification_unavailable(),
	device_login_expired: () => m.device_login_expired(),
	device_login_disabled: () => m.device_login_disabled(),
	email_verification_required: () => m.email_verification_required_error(),
	email_change_not_started: () => m.email_change_not_started(),
	signup_disabled: () => m.auth_signups_closed(),
	oidc_access_denied: () => m.not_allowed_to_access_service()
};

export function getErrorCodeMessage(code: string | null | undefined): string | undefined {
	return code ? codeMessages[code]?.() : undefined;
}

function getApiErrorResponse(e: unknown): ApiErrorResponse | undefined {
	if (!isAxiosError(e)) {
		return undefined;
	}

	const data = e.response?.data;
	if (!data || typeof data !== 'object') {
		return undefined;
	}

	return data as ApiErrorResponse;
}

export function getAxiosErrorMessage(
	e: unknown,
	defaultMessage: string = m.an_unknown_error_occurred()
) {
	const response = getApiErrorResponse(e);
	if (!response) {
		return defaultMessage;
	}

	const codeMessage = getErrorCodeMessage(response.code);
	return codeMessage || (typeof response.detail === 'string' ? response.detail : defaultMessage);
}

export function getAxiosErrorCode(e: unknown): string | undefined {
	return getApiErrorResponse(e)?.code;
}

export function getAxiosErrorRequestId(e: unknown): string | undefined {
	if (!isAxiosError(e)) {
		return undefined;
	}

	const bodyRequestId = getApiErrorResponse(e)?.request_id;
	if (bodyRequestId) {
		return bodyRequestId;
	}

	const headerRequestId = e.response?.headers?.['x-request-id'];
	return typeof headerRequestId === 'string' ? headerRequestId : undefined;
}

export function axiosErrorToast(
	e: unknown,
	defaultMessage: string = m.an_unknown_error_occurred()
) {
	const message = getAxiosErrorMessage(e, defaultMessage);
	toast.error(message);
}

// Thrown when the browser or a password manager can't use a passkey of the previous domain at the current address
export class PreviousDomainPasskeyError extends Error {
	constructor(readonly domain: string) {
		super(`Passkeys for ${domain} can't be used at this address`);
	}
}

export function getWebauthnErrorMessage(e: unknown) {
	const errors = {
		ERROR_CEREMONY_ABORTED: m.authentication_process_was_aborted(),
		ERROR_AUTHENTICATOR_GENERAL_ERROR: m.error_occurred_with_authenticator(),
		ERROR_AUTHENTICATOR_MISSING_DISCOVERABLE_CREDENTIAL_SUPPORT:
			m.authenticator_does_not_support_discoverable_credentials(),
		ERROR_AUTHENTICATOR_MISSING_RESIDENT_KEY_SUPPORT:
			m.authenticator_does_not_support_discoverable_credentials(),
		ERROR_AUTHENTICATOR_PREVIOUSLY_REGISTERED: m.passkey_was_previously_registered(),
		ERROR_AUTHENTICATOR_NO_SUPPORTED_PUBKEYCREDPARAMS_ALG:
			m.authenticator_does_not_support_any_of_the_requested_algorithms(),
		ERROR_INVALID_DOMAIN: m.passkeys_invalid_domain(),
		ERROR_INVALID_RP_ID: m.passkeys_invalid_rp_id(),
		NotSupportedError: m.webauthn_not_supported_by_browser(),
		NotAllowedError: m.webauthn_operation_not_allowed_or_timed_out()
	};

	const response = getApiErrorResponse(e);
	let message: string = m.an_unknown_error_occurred();
	if (e instanceof PreviousDomainPasskeyError) {
		message = m.auth_previous_domain_passkey_unsupported({ domain: e.domain });
	} else if (e instanceof WebAuthnError && e.code in errors) {
		message = errors[e.code as keyof typeof errors];
	} else if (e instanceof WebAuthnError && e.cause instanceof Error && e.cause.name in errors) {
		message = errors[e.cause.name as keyof typeof errors];
	} else if (isAxiosError(e) && (response?.code || response?.detail)) {
		message = getAxiosErrorMessage(e);
	} else if (!browserSupportsWebAuthn()) {
		// The library throws a plain error when the browser has no WebAuthn at all
		message = m.auth_passkeys_not_supported();
	} else {
		console.error(e);
	}
	return message;
}
