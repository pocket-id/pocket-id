import { m } from '#lib/paraglide/messages.js';
import type { UserField, UserFieldAccess } from '#lib/types/user-field.type.ts';
import { z } from 'zod/v4';

export const BUILTIN_KEYS = ['first_name', 'last_name', 'display_name', 'email'] as const;

const isBuiltin = (key: string) => (BUILTIN_KEYS as readonly string[]).includes(key);

// The config value may be missing or not yet loaded, which counts as no fields
export const configuredFields = (value: unknown): UserField[] =>
	Array.isArray(value) ? value : [];

export const accessOf = (field: UserField): UserFieldAccess =>
	field.userAccess ?? (isBuiltin(field.key) ? 'editable' : 'hidden');

// A built-in without an entry is editable and optional, and email is required through the require-email setting instead
export function builtinField(fields: UserField[], key: (typeof BUILTIN_KEYS)[number]): UserField {
	const field = fields.find((f) => f.key === key) ?? { key };
	return { ...field, userAccess: accessOf(field), required: key !== 'email' && !!field.required };
}

// The access levels from the least to the most permissive
const ACCESS_LEVELS: UserFieldAccess[] = ['hidden', 'readonly', 'editable'];

// A function, so the labels follow the language
export const accessOptions = () => [
	{ value: 'hidden' as const, label: m.user_access_hidden_short() },
	{ value: 'readonly' as const, label: m.user_access_readonly_short() },
	{ value: 'editable' as const, label: m.user_access_editable_short() }
];

// Mirrors the server: the most permissive override of the user's groups replaces the default access
export const forGroups = (fields: UserField[], groupIds: string[]): UserField[] =>
	fields.map((field) => {
		const matching = (field.groupAccess ?? [])
			.filter((o) => groupIds.includes(o.groupId))
			.map((o) => o.userAccess);
		if (!matching.length) return field;
		return {
			...field,
			userAccess: matching.reduce((a, b) =>
				ACCESS_LEVELS.indexOf(b) > ACCESS_LEVELS.indexOf(a) ? b : a
			)
		};
	});

export const customFields = (fields: UserField[]) => fields.filter((f) => !isBuiltin(f.key));

export const userCanSee = (field: UserField) => accessOf(field) !== 'hidden';

// Built-ins the user can't change are never validated, as the server ignores them
export const requiredOfUser = (field: UserField) =>
	!!field.required && accessOf(field) === 'editable';

export const userCanEdit = (field: UserField, allowOwnAccountEdit: boolean) =>
	allowOwnAccountEdit && accessOf(field) === 'editable';

// Validates a value as text, so booleans are "true" or "false" and an empty string means no value
export function fieldSchema(field: UserField, required: boolean): z.ZodType<string> {
	let schema = z.string();
	if (field.maxLength) {
		schema = schema.max(field.maxLength, m.field_too_long({ max: field.maxLength }));
	}
	const options = field.options;
	const pattern = compilePattern(field.pattern);
	return schema
		.refine((v) => !required || v !== '', m.this_field_is_required())
		.refine((v) => v === '' || !options || options.includes(v), m.pick_one_of_the_options())
		.refine((v) => v === '' || !pattern || pattern.test(v), m.field_has_the_wrong_format());
}

// The server checks the pattern with Go's regexp, so one that JavaScript can't compile is skipped here
function compilePattern(pattern?: string) {
	if (!pattern) return undefined;
	try {
		return new RegExp(pattern);
	} catch {
		return undefined;
	}
}
