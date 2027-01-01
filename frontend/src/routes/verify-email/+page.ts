import UserService from '#lib/services/user-service.ts';
import { redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url }) => {
	const userService = new UserService();
	const token = url.searchParams.get('token');

	const searchParams = new URLSearchParams();

	await userService
		.verifyEmail(token!)
		.then(() => {
			searchParams.set('emailVerificationState', 'success');
		})
		.catch(() => {
			searchParams.set('emailVerificationState', 'failed');
		});

	return redirect(302, '/settings/account?' + searchParams.toString());
};
