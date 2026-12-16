<script lang="ts">
	import { authPrimaryClass } from '#lib/components/auth/auth-util.ts';
	import FormInput from '#lib/components/form/form-input.svelte';
	import UserFieldInput from '#lib/components/form/user-field-input.svelte';
	import { Button } from '@pocket-id/ui/button';
	import { m } from '#lib/paraglide/messages.js';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import type { UserField } from '#lib/types/user-field.type.ts';
	import type { UserSignUp } from '#lib/types/user.type.ts';
	import { preventDefault } from '#lib/utils/event-util.ts';
	import { createForm } from '#lib/utils/form-util.ts';
	import { emailSchema, emptyToUndefined, usernameSchema } from '#lib/utils/zod-util.ts';
	import {
		builtinField,
		configuredFields,
		customFields,
		fieldSchema
	} from '#lib/utils/user-field-util.ts';
	import { get } from 'svelte/store';
	import { z } from 'zod/v4';

	let {
		callback,
		submitLabel,
		withUserFields = true
	}: {
		callback: (user: UserSignUp) => Promise<void>;
		submitLabel: string;
		// The initial admin signup has no custom fields, as the server ignores them there
		withUserFields?: boolean;
	} = $props();

	const initialData: UserSignUp = {
		firstName: '',
		lastName: '',
		email: '',
		username: ''
	};

	const userFields = configuredFields(get(appConfigStore).userFields);
	const firstNameField = builtinField(userFields, 'first_name');
	const lastNameField = builtinField(userFields, 'last_name');
	const emailField = builtinField(userFields, 'email');
	const editable = (field: UserField) => field.userAccess === 'editable';
	const required = (field: UserField) => field.required && editable(field);
	const definedFields = withUserFields ? customFields(userFields).filter(editable) : [];

	// Built-ins that aren't editable are not shown, so they are not validated either
	const formSchema = z.object({
		firstName: z
			.string()
			.min(required(firstNameField) ? 1 : 0)
			.max(50),
		lastName: emptyToUndefined(
			z
				.string()
				.max(50)
				.optional()
				.refine((v) => !required(lastNameField) || !!v, m.this_field_is_required())
		),
		username: usernameSchema,
		email:
			get(appConfigStore).requireUserEmail && editable(emailField)
				? emailSchema()
				: emptyToUndefined(emailSchema().optional())
	});
	type FormSchema = typeof formSchema;

	const { inputs, ...form } = createForm<FormSchema>(formSchema, initialData);

	let isLoading = $state(false);
	// A required boolean is shown as an explicit "false", while an optional one only creates a claim once touched
	let fieldValues = $state<Record<string, string>>(
		Object.fromEntries(
			definedFields.map((f) => [f.key, f.type === 'boolean' && f.required ? 'false' : ''])
		)
	);
	let fieldErrors = $state<Record<string, string>>({});

	async function onSubmit() {
		const data = form.validate();
		fieldErrors = {};
		for (const field of definedFields) {
			const result = fieldSchema(field, !!field.required).safeParse(fieldValues[field.key]);
			if (!result.success) fieldErrors[field.key] = result.error.issues[0].message;
		}
		if (!data || Object.keys(fieldErrors).length) return;

		isLoading = true;
		await callback({
			...data,
			customFields: Object.fromEntries(Object.entries(fieldValues).filter(([, v]) => v))
		});
		isLoading = false;
	}
</script>

<form onsubmit={preventDefault(onSubmit)} class="flex flex-col gap-4" novalidate>
	<div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
		{#if editable(firstNameField)}
			<FormInput
				label={firstNameField.label ?? m.first_name()}
				optional={!firstNameField.required}
				autocomplete="given-name"
				inputClass="h-(--h-xl)"
				bind:input={$inputs.firstName}
			/>
		{/if}
		{#if editable(lastNameField)}
			<FormInput
				label={lastNameField.label ?? m.last_name()}
				optional={!lastNameField.required}
				autocomplete="family-name"
				inputClass="h-(--h-xl)"
				bind:input={$inputs.lastName}
			/>
		{/if}
	</div>
	<FormInput
		label={m.username()}
		autocomplete="username"
		inputClass="h-(--h-xl)"
		bind:input={$inputs.username}
	/>
	{#if editable(emailField)}
		<FormInput
			label={emailField.label ?? m.email_address()}
			optional={!$appConfigStore.requireUserEmail}
			type="email"
			autocomplete="email"
			inputClass="h-(--h-xl)"
			bind:input={$inputs.email}
		/>
	{/if}
	{#each definedFields as field (field.key)}
		<UserFieldInput
			{field}
			bind:value={() => fieldValues[field.key], (v) => (fieldValues[field.key] = v)}
			error={fieldErrors[field.key]}
		/>
	{/each}
	<Button type="submit" class={authPrimaryClass + ' mt-2'} {isLoading}>{submitLabel}</Button>
</form>
