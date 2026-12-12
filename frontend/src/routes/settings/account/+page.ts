import ApiKeyService from '#lib/services/api-key-service.ts';
import UserService from '#lib/services/user-service.ts';
import { isEmailVerificationPending } from '#lib/utils/email-verification-util.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
	const userService = new UserService();
	const { features, appConfig } = await parent();
	const [account, pendingEmailChange] = await Promise.all([
		userService.getCurrent(),
		userService.getPendingEmailChange().catch(() => null)
	]);

	return {
		account,
		pendingEmailChange,
		// Only the Preferences and Developers tabs show these, so they load without holding up the page
		preferences: userService.getCurrentPreferences(),
		// The backend rejects API keys until the email is verified, and a rejected promise would send the page to the error boundary
		apiKeyCount:
			features?.apiKeys.enabled && !isEmailVerificationPending(account, appConfig)
				? new ApiKeyService()
						.list({ pagination: { page: 1, limit: 1 } })
						.then((res) => res.pagination.totalItems)
				: Promise.resolve(0)
	};
};
