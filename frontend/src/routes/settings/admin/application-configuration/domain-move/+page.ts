import WebAuthnService from '#lib/services/webauthn-service.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async () => ({
	migration: await new WebAuthnService().getMigration()
});
