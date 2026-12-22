export const categories = [
	'general',
	'features',
	'signup',
	'signin',
	'user-fields',
	'email',
	'ldap',
	'oidc',
	'appearance'
] as const;

export type Category = (typeof categories)[number];
