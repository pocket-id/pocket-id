import { m } from '#lib/paraglide/messages.js';
import type { UserField } from '#lib/types/claim-mapping-policy.type.ts';

export const claimsCount = (count: number) => m.claims_count({ count });

export const clientsCount = (count: number) => m.clients_count({ count });

export const policyHref = (id: string) => `/settings/admin/claim-mappings/${id}`;

export function userFieldLabel(field: UserField) {
	const labels: Record<UserField, () => string> = {
		id: m.user_id,
		email: m.email,
		email_verified: m.email_verified,
		first_name: m.first_name,
		last_name: m.last_name,
		full_name: m.full_name,
		display_name: m.display_name,
		username: m.username,
		locale: m.locale,
		picture: m.profile_picture,
		groups: m.groups,
		client_groups: m.groups_the_client_allows
	};
	return labels[field]();
}
