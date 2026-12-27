import UserService from '#lib/services/user-service.ts';

export const memberPageSizes = [50, 100];

export const listMembers = (
	groupId: string,
	{ search = '', page = 1, limit = memberPageSizes[0] } = {},
	signal?: AbortSignal
) =>
	new UserService().list(
		{
			inGroup: groupId,
			search,
			pagination: { page, limit },
			sort: { column: 'displayName', direction: 'asc' }
		},
		signal
	);
