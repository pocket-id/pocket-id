export type UserFieldAccess = 'hidden' | 'readonly' | 'editable';
export type UserFieldType = 'text' | 'multiline' | 'boolean' | 'select';

// Mirrors the USER_FIELDS JSON, where defaults are left out: built-ins are editable, custom fields are hidden text
export type UserField = {
	key: string;
	label?: string;
	type?: UserFieldType;
	required?: boolean;
	userAccess?: UserFieldAccess;
	options?: string[];
	pattern?: string;
	maxLength?: number;
	// Overrides userAccess for the members of a group
	groupAccess?: { groupId: string; userAccess: UserFieldAccess }[];
};
