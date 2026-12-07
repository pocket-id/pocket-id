import type { CustomClaim } from './custom-claim.type';
import type { OidcClientMetaData } from './oidc.type';
import type { User } from './user.type';

export type UserGroup = {
	id: string;
	friendlyName: string;
	name: string;
	notes: string;
	createdAt: string;
	customClaims: CustomClaim[];
	ldapId?: string;
	users: User[];
	allowedClients: OidcClientMetaData[];
};

export type UserGroupMinimal = Omit<UserGroup, 'notes' | 'users' | 'allowedClients'> & {
	userCount: number;
};

export type UserGroupCreate = Pick<UserGroup, 'friendlyName' | 'name' | 'notes' | 'ldapId'>;
