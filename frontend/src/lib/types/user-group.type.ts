import type { CustomClaim } from './custom-claim.type';
import type { ClientMetaData } from './oidc.type';

export type UserGroup = {
	id: string;
	friendlyName: string;
	name: string;
	notes: string;
	createdAt: string;
	customClaims: CustomClaim[];
	ldapId?: string;
	allowedClients: ClientMetaData[];
};

export type UserGroupMinimal = Omit<UserGroup, 'notes' | 'allowedClients'> & {
	userCount: number;
};

export type UserGroupCreate = Pick<UserGroup, 'friendlyName' | 'name' | 'notes' | 'ldapId'>;
