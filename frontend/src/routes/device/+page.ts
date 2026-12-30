import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url }) => {
	// Cleaned like a pasted code, because the cells only show eight characters and anything else would keep the button disabled
	const code = url.searchParams
		.get('user_code')
		?.replace(/[^a-zA-Z0-9]/g, '')
		.slice(0, 8);

	return {
		code
	};
};
