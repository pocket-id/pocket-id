import { m } from '#lib/paraglide/messages.js';

export type ScopeLevel = 'none' | 'read' | 'write';
export type ScopePreset = 'full' | 'read' | 'custom';

export type ScopeResource = {
	id: string;
	label: () => string;
	description: () => string;
	// The Solar icon of the matching page in the navigation, shown next to the scope on the consent screen
	icon: string;
	admin: boolean;
	read?: string;
	// A resource without a read scope uses its write scope for reading and changing alike
	write?: string;
};

// Mirrors the scopes of the backend catalog in internal/authz/scope.go that API keys and OAuth clients can hold
export const scopeResources: ScopeResource[] = [
	{
		id: 'account',
		icon: 'user-id',
		label: m.scope_account,
		description: m.scope_account_description,
		admin: false,
		read: 'account:read',
		write: 'account:write'
	},
	{
		id: 'passkeys',
		icon: 'face-scan-square',
		label: m.passkeys,
		description: m.scope_passkeys_description,
		admin: false,
		write: 'account:passkeys'
	},
	{
		id: 'apps',
		icon: 'widget',
		label: m.my_apps,
		description: m.scope_apps_description,
		admin: false,
		write: 'account:apps'
	},
	{
		id: 'activity',
		icon: 'history',
		label: m.activity,
		description: m.scope_activity_description,
		admin: false,
		read: 'account:audit-logs'
	},
	{
		id: 'api-keys',
		icon: 'key',
		label: m.api_keys,
		description: m.scope_api_keys_description,
		admin: false,
		write: 'account:api-keys'
	},
	{
		id: 'users',
		icon: 'user',
		label: m.users,
		description: m.scope_users_description,
		admin: true,
		read: 'users:read',
		write: 'users:write'
	},
	{
		id: 'login-codes',
		icon: 'password-minimalistic-input',
		label: m.scope_login_codes,
		description: m.scope_login_codes_description,
		admin: true,
		write: 'users:login-codes'
	},
	{
		id: 'invitations',
		icon: 'user-plus-rounded',
		label: m.scope_invitations,
		description: m.scope_invitations_description,
		admin: true,
		write: 'users:invite'
	},
	{
		id: 'groups',
		icon: 'users-group-rounded',
		label: m.groups,
		description: m.scope_groups_description,
		admin: true,
		read: 'groups:read',
		write: 'groups:write'
	},
	{
		id: 'oidc-clients',
		icon: 'blocks',
		label: m.oidc_clients,
		description: m.scope_oidc_clients_description,
		admin: true,
		read: 'oidc-clients:read',
		write: 'oidc-clients:write'
	},
	{
		id: 'claim-mappings',
		icon: 'code',
		label: m.claim_mappings,
		description: m.scope_claim_mappings_description,
		admin: true,
		read: 'oidc-claim-mapping-policies:read',
		write: 'oidc-claim-mapping-policies:write'
	},
	{
		id: 'apis',
		icon: 'server',
		label: m.apis,
		description: m.scope_apis_description,
		admin: true,
		read: 'apis:read',
		write: 'apis:write'
	},
	{
		id: 'config',
		icon: 'tuning-2',
		label: m.configuration,
		description: m.scope_config_description,
		admin: true,
		read: 'config:read',
		write: 'config:write'
	},
	{
		id: 'audit-log',
		icon: 'document-text',
		label: m.audit_log,
		description: m.scope_audit_log_description,
		admin: true,
		read: 'audit-logs:read'
	},
	{
		id: 'admin-access',
		icon: 'shield-user',
		label: m.scope_admin_access,
		description: m.scope_admin_access_description,
		admin: true,
		write: 'admin-access:write'
	}
];

export const resourcesFor = (isAdmin: boolean) =>
	scopeResources.filter((resource) => isAdmin || !resource.admin);

export const grantableScopes = (isAdmin: boolean) =>
	resourcesFor(isAdmin).flatMap((r) => [r.read, r.write].filter((s): s is string => !!s));

export const readOnlyScopes = (isAdmin: boolean) =>
	resourcesFor(isAdmin).flatMap((r) => (r.read ? [r.read] : []));

const sameScopes = (a: string[], b: string[]) =>
	a.length === b.length && b.every((scope) => a.includes(scope));

export function presetOf(scopes: string[], isAdmin: boolean): ScopePreset {
	if (sameScopes(scopes, grantableScopes(isAdmin))) return 'full';
	if (sameScopes(scopes, readOnlyScopes(isAdmin))) return 'read';
	return 'custom';
}

export function levelOf(resource: ScopeResource, scopes: string[]): ScopeLevel {
	if (resource.write && scopes.includes(resource.write)) return 'write';
	if (resource.read && scopes.includes(resource.read)) return 'read';
	return 'none';
}

// Write includes read, so a write level stores both scopes
export function withLevel(resource: ScopeResource, scopes: string[], level: ScopeLevel) {
	const rest = scopes.filter((scope) => scope !== resource.read && scope !== resource.write);
	const added =
		level === 'none' ? [] : level === 'read' ? [resource.read] : [resource.read, resource.write];
	return [...rest, ...added.filter((s): s is string => !!s)];
}

export function presetLabel(scopes: string[], isAdmin: boolean) {
	const preset = presetOf(scopes, isAdmin);
	if (preset === 'full') return m.full_access();
	if (preset === 'read') return m.read_only();
	const count = resourcesFor(isAdmin).filter((r) => levelOf(r, scopes) !== 'none').length;
	return m.custom_scope_count({ count });
}

// A client acting as itself has no account, so it can only hold admin scopes
export const isAdminScope = (scope: string) =>
	scopeResources.some((r) => r.admin && (r.read === scope || r.write === scope));

// Admin access lets a credential reach every other scope, for example by making a user an admin or granting a client more access to Pocket ID's own API
export const isAdminEquivalentScope = (scope: string) => scope === 'admin-access:write';

// Labels a single scope, such as a permission of the built-in Pocket ID API, with the same words the API key picker uses
export function scopeLabel(scope: string): { name: string; description?: string; icon?: string } {
	const resource = scopeResources.find((r) => r.read === scope || r.write === scope);
	if (!resource) return { name: scope };
	// A resource with a single scope needs no level next to its name
	const level =
		!resource.read || !resource.write ? '' : scope === resource.read ? m.read() : m.write();
	return {
		name: level ? `${resource.label()} · ${level}` : resource.label(),
		description: resource.description(),
		icon: resource.icon
	};
}
