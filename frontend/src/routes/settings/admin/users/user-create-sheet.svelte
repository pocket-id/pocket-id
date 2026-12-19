<script lang="ts">
	import { goto } from '$app/navigation';
	import FormInput from '#lib/components/form/form-input.svelte';
	import UserFieldInput from '#lib/components/form/user-field-input.svelte';
	import UserGroupInput from '#lib/components/form/user-group-input.svelte';
	import SettingRow from '#lib/components/setting-row.svelte';
	import { Button } from '@pocket-id/ui/button';
	import { Checkbox } from '@pocket-id/ui/checkbox';
	import * as Sheet from '@pocket-id/ui/sheet';
	import { Switch } from '@pocket-id/ui/switch';
	import { m } from '#lib/paraglide/messages.js';
	import CustomClaimService from '#lib/services/custom-claim-service.ts';
	import UserService from '#lib/services/user-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import type { User } from '#lib/types/user.type.ts';
	import { axiosErrorToast } from '#lib/utils/error-util.ts';
	import { preventDefault } from '#lib/utils/event-util.ts';
	import { createForm } from '#lib/utils/form-util.ts';
	import {
		builtinField,
		configuredFields,
		customFields,
		fieldSchema
	} from '#lib/utils/user-field-util.ts';
	import { emailSchema, emptyToUndefined, usernameSchema } from '#lib/utils/zod-util.ts';
	import { toast } from 'svelte-sonner';
	import { untrack } from 'svelte';
	import { get } from 'svelte/store';
	import { z } from 'zod/v4';

	let {
		open = $bindable(),
		emailsVerifiedPerDefault,
		customClaimsEnabled
	}: { open: boolean; emailsVerifiedPerDefault: boolean; customClaimsEnabled: boolean } = $props();

	const userService = new UserService();
	const customClaimService = new CustomClaimService();
	const formId = $props.id();

	let isLoading = $state(false);
	let groupIds = $state<string[]>([]);

	const configured = configuredFields(get(appConfigStore).userFields);
	const required = {
		firstName: !!builtinField(configured, 'first_name').required,
		lastName: !!builtinField(configured, 'last_name').required,
		displayName: !!builtinField(configured, 'display_name').required
	};
	const definedFields = customClaimsEnabled
		? customFields(configured).filter((f) => f.required)
		: [];
	let claimValues = $state<Record<string, string>>({});
	let claimErrors = $state<Record<string, string | undefined>>({});

	const text = (max: number, isRequired: boolean) =>
		isRequired ? z.string().min(1, m.this_field_is_required()).max(max) : z.string().max(max);

	const formSchema = z.object({
		firstName: text(50, required.firstName),
		lastName: required.lastName ? text(50, true) : emptyToUndefined(z.string().max(50)),
		displayName: text(100, required.displayName),
		username: usernameSchema,
		email: get(appConfigStore).requireUserEmail ? emailSchema() : emptyToUndefined(emailSchema()),
		emailVerified: z.boolean(),
		isAdmin: z.boolean()
	});

	const formStore = createForm(formSchema, {
		firstName: '',
		lastName: '',
		displayName: '',
		username: '',
		email: '',
		emailVerified: emailsVerifiedPerDefault,
		isAdmin: false
	});
	const { inputs } = formStore;

	// The display name follows the first and last name until it is edited by hand
	let displayNameEdited = false;
	function onNameInput() {
		if (displayNameEdited) return;
		$inputs.displayName.value = [$inputs.firstName.value, $inputs.lastName?.value]
			.filter(Boolean)
			.join(' ')
			.trim();
	}

	// A closed sheet starts empty the next time it opens
	$effect(() => {
		if (open) return;
		untrack(() => {
			formStore.reset();
			groupIds = [];
			claimValues = {};
			claimErrors = {};
			displayNameEdited = false;
		});
	});

	async function onSubmit() {
		const data = formStore.validate();
		claimErrors = Object.fromEntries(
			definedFields.map((field) => {
				const result = fieldSchema(field, true).safeParse(claimValues[field.key] ?? '');
				return [field.key, result.success ? undefined : result.error.issues[0].message];
			})
		);
		if (!data || Object.values(claimErrors).some(Boolean)) return;
		isLoading = true;
		let user: User | undefined;
		try {
			user = await userService.create({ ...data, disabled: false });
			if (groupIds.length) await userService.updateUserGroups(user.id, groupIds);
			const claims = Object.entries(claimValues)
				.filter(([, value]) => value)
				.map(([key, value]) => ({ key, value }));
			// The default claims of the new user stay next to the entered values
			const kept = (user.customClaims ?? []).filter((c) => !(c.key in claimValues));
			if (claims.length)
				await customClaimService.updateUserCustomClaims(user.id, [...kept, ...claims]);
			toast.success(m.name_added({ name: user.displayName }));
		} catch (e) {
			axiosErrorToast(e);
		} finally {
			isLoading = false;
		}
		// Once the user exists its page shows what was saved, also when a later step failed
		if (user) {
			open = false;
			goto(`/settings/admin/users/${user.id}`);
		}
	}
</script>

<Sheet.Root bind:open>
	<Sheet.Content title={m.add_user()}>
		<form id={formId} onsubmit={preventDefault(onSubmit)} class="flex flex-col gap-6" novalidate>
			<div class="grid gap-x-4 gap-y-6 sm:grid-cols-2">
				<FormInput
					label={m.first_name()}
					optional={!required.firstName}
					bind:input={$inputs.firstName}
					onInput={onNameInput}
				/>
				<FormInput
					label={m.last_name()}
					optional={!required.lastName}
					bind:input={$inputs.lastName}
					onInput={onNameInput}
				/>
			</div>
			<FormInput
				label={m.display_name()}
				optional={!required.displayName}
				bind:input={$inputs.displayName}
				onInput={() => (displayNameEdited = true)}
			/>
			<FormInput label={m.username()} bind:input={$inputs.username} />
			<div class="flex flex-col gap-3">
				<FormInput
					label={m.email()}
					optional={!$appConfigStore.requireUserEmail}
					type="email"
					bind:input={$inputs.email}
				/>
				{#if $appConfigStore.emailVerification !== 'disabled'}
					<label class="text-control text-fg flex items-center gap-3 font-medium">
						<Checkbox bind:checked={$inputs.emailVerified.value} />
						{m.email_address_is_verified()}
					</label>
				{/if}
			</div>
			{#each definedFields as field (field.key)}
				<UserFieldInput
					{field}
					bind:value={() => claimValues[field.key] ?? '', (v) => (claimValues[field.key] = v)}
					error={claimErrors[field.key]}
				/>
			{/each}
			<section class="flex flex-col gap-2 border-t pt-6">
				<h3 class="text-title text-fg">{m.access()}</h3>
				<FormInput labelFor="default-groups" label={m.groups()}>
					<UserGroupInput bind:selectedGroupIds={groupIds} />
				</FormInput>
				<SettingRow
					title={m.admin_privileges()}
					description={m.admins_have_full_access_to_the_admin_panel()}
				>
					{#snippet control(props)}
						<Switch {...props} bind:checked={$inputs.isAdmin.value} />
					{/snippet}
				</SettingRow>
			</section>
		</form>
		{#snippet footer()}
			<Button variant="ghost" onclick={() => (open = false)}>{m.cancel()}</Button>
			<Button type="submit" form={formId} {isLoading}>{m.add_user()}</Button>
		{/snippet}
	</Sheet.Content>
</Sheet.Root>
