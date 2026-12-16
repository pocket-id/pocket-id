<script lang="ts">
	import FormInput from '#lib/components/form/form-input.svelte';
	import UserFieldInput from '#lib/components/form/user-field-input.svelte';
	import { Badge } from '@pocket-id/ui/badge';
	import { Button } from '@pocket-id/ui/button';
	import * as Field from '@pocket-id/ui/field';
	import { Input } from '@pocket-id/ui/input';
	import { m } from '#lib/paraglide/messages.js';
	import UserService from '#lib/services/user-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import userStore from '#lib/stores/user-store.ts';
	import type { UserField } from '#lib/types/user-field.type.ts';
	import type { AccountUpdate, EmailChange, User } from '#lib/types/user.type.ts';
	import { isEmailVerificationPending } from '#lib/utils/email-verification-util.ts';
	import { axiosErrorToast } from '#lib/utils/error-util.ts';
	import { createForm } from '#lib/utils/form-util.ts';
	import { trackFormChanges, trackUnsavedValue } from '#lib/utils/unsaved-changes-util.svelte.ts';
	import {
		builtinField,
		configuredFields,
		customFields,
		fieldSchema,
		userCanEdit,
		userCanSee
	} from '#lib/utils/user-field-util.ts';
	import { emailSchema, emptyToUndefined, usernameSchema } from '#lib/utils/zod-util.ts';
	import LockIcon from '~icons/solar/lock-bold-duotone';
	import Undo2Icon from '~icons/solar/undo-left-bold';
	import { toast } from 'svelte-sonner';
	import { get } from 'svelte/store';
	import { z } from 'zod/v4';

	let {
		account,
		pendingEmailChange: initialPendingEmailChange
	}: {
		account: User;
		pendingEmailChange: EmailChange | null;
	} = $props();

	const userService = new UserService();
	const emailId = $props.id();

	let pendingEmailChange = $state(initialPendingEmailChange);
	let hasManualDisplayNameEdit = $state(
		!!account.displayName &&
			account.displayName !== [account.firstName, account.lastName].filter(Boolean).join(' ')
	);

	const readOnlyReason = $derived(
		account.ldapId && $appConfigStore.ldapEnabled
			? m.profile_managed_by_ldap()
			: !$appConfigStore.allowOwnAccountEdit
				? m.profile_editing_disabled()
				: undefined
	);

	const emailStatus = $derived.by(() => {
		if ($appConfigStore.emailVerification === 'disabled' || !$userStore?.email) return undefined;
		if ($userStore.emailVerified)
			return { variant: 'success' as const, label: m.email_status_verified() };
		if (isEmailVerificationPending($userStore, $appConfigStore)) {
			return { variant: 'destructive' as const, label: m.email_status_verification_required() };
		}
		return { variant: 'warning' as const, label: m.email_status_unverified() };
	});

	const userFields = configuredFields(get(appConfigStore).userFields);
	const firstNameField = builtinField(userFields, 'first_name');
	const lastNameField = builtinField(userFields, 'last_name');
	const displayNameField = builtinField(userFields, 'display_name');
	const emailField = builtinField(userFields, 'email');
	const shown = (field: { userAccess?: string }) => field.userAccess !== 'hidden';
	// Built-ins the user can't change are never validated, as the server ignores them
	const requiredWhenEditable = (field: UserField) =>
		!!field.required && field.userAccess === 'editable';
	const builtinReadonly = (field: UserField) => !!readOnlyReason || field.userAccess !== 'editable';

	const formSchema = z.object({
		firstName: z
			.string()
			.min(requiredWhenEditable(firstNameField) ? 1 : 0)
			.max(50),
		lastName: emptyToUndefined(
			z
				.string()
				.max(50)
				.optional()
				.refine((v) => !requiredWhenEditable(lastNameField) || !!v, m.this_field_is_required())
		),
		displayName: z
			.string()
			.min(requiredWhenEditable(displayNameField) ? 1 : 0)
			.max(100),
		username: usernameSchema,
		email: get(appConfigStore).requireUserEmail
			? emailSchema()
			: emptyToUndefined(emailSchema().optional())
	});
	type FormSchema = typeof formSchema;

	const formStore = createForm<FormSchema>(formSchema, {
		...account,
		email: account.email || ''
	});
	const { inputs } = formStore;

	function onNameInput() {
		// A display name that isn't editable keeps its saved value
		if (
			!hasManualDisplayNameEdit &&
			displayNameField.userAccess === 'editable' &&
			!readOnlyReason
		) {
			$inputs.displayName.value = `${$inputs.firstName.value}${
				$inputs.lastName?.value ? ' ' + $inputs.lastName.value : ''
			}`.trim();
		}
	}

	trackFormChanges(
		() => formStore,
		async (data: AccountUpdate) => {
			const saved = await userService.updateCurrent(data);
			userStore.setUser(saved);

			// A verified email is only replaced once the new address is confirmed, so keep showing the email that is still in effect
			// The saved data becomes the new baseline, so it has to carry that email as well
			if (saved.email && data.email && saved.email !== data.email) {
				pendingEmailChange = await userService.getPendingEmailChange().catch(() => null);
				data.email = saved.email;
				formStore.setValue('email', saved.email);
			}
		}
	);

	// Only the user's own values of fields they can see are shown, and the editable ones are saved separately from the form
	const definedFields = customFields(userFields).filter(userCanSee);
	const editableKeys = definedFields
		.filter((f) => userCanEdit(f, $appConfigStore.allowOwnAccountEdit))
		.map((f) => f.key);
	const claimsToValues = (claims: User['customClaims']) =>
		Object.fromEntries(
			definedFields.map((f) => [f.key, claims.find((c) => c.key === f.key)?.value ?? ''])
		);
	let fieldValues = $state(claimsToValues(account.customClaims));
	let savedValues = $state({ ...fieldValues });

	const changedKeys = () => editableKeys.filter((key) => fieldValues[key] !== savedValues[key]);
	const fieldError = (field: (typeof definedFields)[number]) => {
		if (!changedKeys().includes(field.key)) return undefined;
		const result = fieldSchema(field, !!field.required).safeParse(fieldValues[field.key]);
		return result.success ? undefined : result.error.issues[0].message;
	};

	trackUnsavedValue(
		() => ({ ...fieldValues }),
		(values) => (fieldValues = values),
		async (values) => {
			const changed = Object.fromEntries(changedKeys().map((key) => [key, values[key]]));
			savedValues = claimsToValues(await userService.updateCurrentUserFields(changed));
			fieldValues = { ...savedValues };
		},
		{ validate: () => !definedFields.some(fieldError) }
	);

	async function cancelEmailChange() {
		await userService
			.cancelEmailChange()
			.then(() => {
				pendingEmailChange = null;
				toast.success(m.email_change_canceled());
			})
			.catch(axiosErrorToast);
	}
</script>

<div class="flex flex-col gap-3">
	{#if readOnlyReason}
		<p class="text-caption text-fg-muted flex items-start gap-1.5">
			<LockIcon class="mt-[3px] size-3 shrink-0" />
			{readOnlyReason}
		</p>
	{/if}
	<form class="grid gap-4 sm:grid-cols-2">
		{#if shown(firstNameField)}
			<FormInput
				label={firstNameField.label ?? m.first_name()}
				optional={!firstNameField.required}
				bind:input={$inputs.firstName}
				onInput={onNameInput}
				readonly={builtinReadonly(firstNameField)}
			/>
		{/if}
		{#if shown(lastNameField)}
			<FormInput
				label={lastNameField.label ?? m.last_name()}
				optional={!lastNameField.required}
				bind:input={$inputs.lastName}
				onInput={onNameInput}
				readonly={builtinReadonly(lastNameField)}
			/>
		{/if}
		{#if shown(displayNameField)}
			<FormInput
				label={displayNameField.label ?? m.display_name()}
				optional={!displayNameField.required}
				bind:input={$inputs.displayName}
				onInput={() => (hasManualDisplayNameEdit = true)}
				readonly={builtinReadonly(displayNameField)}
			/>
		{/if}
		<FormInput label={m.username()} bind:input={$inputs.username} readonly={!!readOnlyReason} />
		{#if shown(emailField)}
			<FormInput
				label={emailField.label ?? m.email()}
				labelFor={emailId}
				optional={!$appConfigStore.requireUserEmail}
				readonly={builtinReadonly(emailField)}
				class="sm:col-span-2"
			>
				<!-- The status is the field's helper line, and on phones it sits between the field and its action -->
				<div class="grid gap-x-4 gap-y-1.5 sm:grid-cols-2 sm:items-center">
					<Input
						id={emailId}
						type="email"
						autocomplete="email"
						aria-invalid={!!$inputs.email.error}
						aria-describedby="{emailId}-helper"
						readonly={builtinReadonly(emailField)}
						bind:value={
							() => $inputs.email.value,
							(value) => {
								$inputs.email.value = value;
								$inputs.email.error = null;
							}
						}
					/>
					{#if $inputs.email.error}
						<Field.Error id="{emailId}-helper" class="sm:row-start-2">
							{$inputs.email.error}
						</Field.Error>
					{:else if pendingEmailChange || emailStatus}
						<p
							id="{emailId}-helper"
							class="text-caption text-fg-muted wrap-anywhere sm:row-start-2"
						>
							{#if pendingEmailChange}
								{m.email_change_waiting({ email: pendingEmailChange.email })}
							{:else if emailStatus}
								<Badge variant={emailStatus.variant} class="text-caption align-top">
									{emailStatus.label}
								</Badge>
							{/if}
						</p>
					{/if}
					{#if pendingEmailChange}
						<Button
							variant="secondary"
							size="sm"
							class="justify-self-start max-sm:mt-1.5 sm:col-start-2 sm:row-start-1"
							usePromiseLoading
							onclick={cancelEmailChange}
						>
							<Undo2Icon class="rtl:-scale-x-100" />
							{m.cancel_email_change()}
						</Button>
					{/if}
				</div>
			</FormInput>
		{/if}
		{#if definedFields.length}
			<div class="flex flex-col gap-4 sm:col-span-2">
				{#each definedFields as field (field.key)}
					<UserFieldInput
						{field}
						readonly={!editableKeys.includes(field.key)}
						bind:value={() => fieldValues[field.key], (v) => (fieldValues[field.key] = v)}
						error={fieldError(field)}
					/>
				{/each}
			</div>
		{/if}
	</form>
</div>
