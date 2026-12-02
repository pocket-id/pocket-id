import ApiKeyService from '#lib/services/api-key-service.ts';
import UserService from '#lib/services/user-service.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
	const userService = new UserService();
	const { features } = await parent();
	const [account, pendingEmailChange] = await Promise.all([
		userService.getCurrent(),
		userService.getPendingEmailChange().catch(() => null)
	]);

	return {
		account,
		pendingEmailChange,
		// Only the Preferences and Developers tabs show these, so they load without holding up the page
		preferences: userService.getCurrentPreferences(),
		apiKeyCount: features?.apiKeys.enabled
			? new ApiKeyService()
					.list({ pagination: { page: 1, limit: 1 } })
					.then((res) => res.pagination.totalItems)
			: Promise.resolve(0)
	};
};
