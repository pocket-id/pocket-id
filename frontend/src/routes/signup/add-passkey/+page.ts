import UserService from '#lib/services/user-service.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async () => ({
	// Users who get login codes by email still have a way back in, so their preferences decide whether skipping needs a warning
	preferences: await new UserService().getCurrentPreferences()
});
