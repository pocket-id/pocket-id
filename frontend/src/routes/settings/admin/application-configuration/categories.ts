export const categories = [
	'general',
	'features',
	'signup',
	'signin',
	'email',
	'ldap',
	'oidc',
	'appearance'
] as const;

export type Category = (typeof categories)[number];
