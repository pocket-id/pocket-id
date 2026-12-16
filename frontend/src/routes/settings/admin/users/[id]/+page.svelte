<script lang="ts">
	import CustomClaimsInput from '#lib/components/form/custom-claims-input.svelte';
	import UserFieldInput from '#lib/components/form/user-field-input.svelte';
	import ClientAvatar from '#lib/components/client-avatar.svelte';
	import GroupList from '#lib/components/group-list.svelte';
	import PageHeader from '#lib/components/page-header.svelte';
	import SettingsSection from '#lib/components/settings-section.svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import type { CustomClaim } from '#lib/types/custom-claim.type.ts';
	import { Badge } from '@pocket-id/ui/badge';
	import { Button } from '@pocket-id/ui/button';
	import * as DropdownMenu from '@pocket-id/ui/dropdown-menu';
	import HashTabs from '#lib/components/hash-tabs.svelte';
	import * as Tabs from '@pocket-id/ui/tabs';
	import { m } from '#lib/paraglide/messages.js';
	import CustomClaimService from '#lib/services/custom-claim-service.ts';
	import UserGroupService from '#lib/services/user-group-service.ts';
	import UserService from '#lib/services/user-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import userStore from '#lib/stores/user-store.ts';
	import type { UserGroupMinimal } from '#lib/types/user-group.type.ts';
	import { axiosErrorToast } from '#lib/utils/error-util.ts';
	import { customFields, fieldSchema } from '#lib/utils/user-field-util.ts';
	import { trackUnsavedValue } from '#lib/utils/unsaved-changes-util.svelte.ts';
	import CopyIcon from '~icons/solar/copy-bold';
	import EllipsisIcon from '~icons/solar/menu-dots-bold';
	import KeyRoundIcon from '~icons/solar/key-minimalistic-bold';
	import LockIcon from '~icons/solar/lock-bold-duotone';
	import PlusIcon from '~icons/solar/add-circle-bold';
	import Trash2Icon from '~icons/solar/trash-bin-minimalistic-bold';
	import UserCheckIcon from '~icons/solar/user-check-rounded-bold';
	import UserXIcon from '~icons/solar/user-block-rounded-bold';
	import { toast } from 'svelte-sonner';
	import PickerDialog, { groupsConfirmLabel } from '../../user-groups/picker-dialog.svelte';
	import LoginCodeDialog from '../login-code-dialog.svelte';
	import { backNavigate } from '../navigate-back-util';
	import { confirmDeleteUsers, confirmDisableUsers, enableUsers } from '../user-actions';
	import UserForm from '../user-form.svelte';
	import UserStatus from '../user-status.svelte';
	import AdminPasskeyList from './admin-passkey-list.svelte';
	import AdminSessionList from './admin-session-list.svelte';

	let { data } = $props();
	let user = $state(data.user);
	let passkeys = $state(data.passkeys);
	let sessions = $state(data.sessions);
	let tab = $state('general');
	let loginCodeUser = $state<typeof user | null>(null);
	let groupPickerOpen = $state(false);

	const userService = new UserService();
	const userGroupService = new UserGroupService();
	const customClaimService = new CustomClaimService();
	const backNavigation = backNavigate('/settings/admin/users');

	const isMe = $derived(user.id === $userStore?.id);
	const readOnly = $derived(!!user.ldapId && $appConfigStore.ldapEnabled);
	const firstName = $derived(user.firstName || user.displayName);
	const definedFields = $derived(
		customFields(Array.isArray($appConfigStore.userFields) ? $appConfigStore.userFields : [])
	);

	trackUnsavedValue(
		() => user.customClaims,
		(customClaims) => (user.customClaims = customClaims),
		(customClaims) => customClaimService.updateUserCustomClaims(user.id, customClaims),
		{
			validate: () =>
				!user.customClaims.some((c) => freeClaims.has(c) && definedKeys.includes(c.key))
		}
	);

	const definedKeys = $derived(definedFields.map((f) => f.key));
	// Free-form rows can hold a defined key while it is typed, and the defined fields leave them alone
	let freeClaims = $state(new SvelteSet<CustomClaim>());
	const isFieldClaim = (key: string) => (c: CustomClaim) => c.key === key && !freeClaims.has(c);
	const claimValue = (key: string) => user.customClaims.find(isFieldClaim(key))?.value ?? '';

	// An empty value removes the claim, so an untouched field never creates one
	function setClaimValue(key: string, value: string) {
		const exists = user.customClaims.some((c) => c.key === key);
		if (!value) user.customClaims = user.customClaims.filter((c) => c.key !== key);
		else if (exists)
			user.customClaims = user.customClaims.map((c) => (c.key === key ? { key, value } : c));
		else user.customClaims = [...user.customClaims, { key, value }];
	}

	const fieldError = (field: (typeof definedFields)[number], value: string) => {
		const result = fieldSchema(field, false).safeParse(value);
		return result.success ? undefined : result.error.issues[0].message;
	};

	async function reloadUser() {
		user = await userService.get(user.id);
	}

	// Group changes save at once, and Undo puts the previous memberships back
	async function setGroups(groupIds: string[]) {
		user.userGroups = (await userService.updateUserGroups(user.id, groupIds)).userGroups;
	}

	async function addToGroups(groupIds: string[]) {
		await setGroups([...user.userGroups.map((g) => g.id), ...groupIds]);
		toast.success(m.group_memberships_updated());
	}

	async function removeFromGroup(group: UserGroupMinimal) {
		const before = user.userGroups.map((g) => g.id);
		try {
			await setGroups(before.filter((id) => id !== group.id));
			toast.success(m.name_removed_from_group({ name: firstName, group: group.friendlyName }), {
				action: { label: m.undo(), onClick: () => setGroups(before).catch(axiosErrorToast) }
			});
		} catch (e) {
			axiosErrorToast(e);
		}
	}

	async function copyUserId() {
		await navigator.clipboard.writeText(user.id);
		toast.success(m.user_id_copied());
	}
</script>

<svelte:head>
	<title>{user.displayName}</title>
</svelte:head>

{#snippet GroupRow(group: UserGroupMinimal)}
	<ClientAvatar id={group.id} name={group.friendlyName} hasLogo={false} size={24} />
	<span class="text-control text-fg min-w-0 flex-1 truncate font-medium">{group.friendlyName}</span>
	<span class="text-caption text-fg-muted">
		{m.members_count({ count: group.userCount })}
	</span>
{/snippet}

{#snippet count(n: number)}
	<span class="text-fg-muted tabular-nums">{n}</span>
{/snippet}

<div class="flex flex-col gap-8">
	<PageHeader
		title={user.displayName}
		breadcrumbs={[
			{ label: m.administration() },
			{ label: m.users(), href: '/settings/admin/users' }
		]}
	>
		{#snippet status()}
			<UserStatus {user} />
		{/snippet}
		{#snippet tags()}
			<span class="min-w-0 wrap-anywhere">{user.email || m.no_email_address()}</span>
			{#if user.isAdmin}<Badge>{m.admin()}</Badge>{/if}
			{#if readOnly}<Badge>{m.ldap()}</Badge>{/if}
			{#if isMe}<Badge>{m.you()}</Badge>{/if}
		{/snippet}
		{#snippet actions()}
			{#if user.disabled}
				<Button
					variant="secondary"
					usePromiseLoading
					onclick={() => enableUsers([user], reloadUser)}
				>
					<UserCheckIcon />
					{m.enable_user()}
				</Button>
			{:else}
				<Button variant="secondary" onclick={() => (loginCodeUser = user)}>
					<KeyRoundIcon />
					{m.login_code_ellipsis()}
				</Button>
			{/if}
			<DropdownMenu.Root>
				<DropdownMenu.Trigger>
					{#snippet child({ props })}
						<Button {...props} variant="outline" size="icon" aria-label={m.more_actions()}>
							<EllipsisIcon />
						</Button>
					{/snippet}
				</DropdownMenu.Trigger>
				<DropdownMenu.Content align="end">
					<DropdownMenu.Item onclick={copyUserId}>
						<CopyIcon />
						{m.copy_user_id()}
					</DropdownMenu.Item>
					{#if !user.disabled && !readOnly}
						<DropdownMenu.Item
							disabled={isMe}
							onclick={() => confirmDisableUsers([user], reloadUser)}
						>
							<UserXIcon />
							{m.disable_user_ellipsis()}
						</DropdownMenu.Item>
					{/if}
					{#if !readOnly || user.disabled}
						<DropdownMenu.Separator />
						<DropdownMenu.Item
							variant="destructive"
							disabled={isMe}
							onclick={() => confirmDeleteUsers([user], backNavigation.leave)}
						>
							<Trash2Icon />
							{m.delete_user_ellipsis()}
						</DropdownMenu.Item>
					{/if}
				</DropdownMenu.Content>
			</DropdownMenu.Root>
		{/snippet}
	</PageHeader>

	<HashTabs bind:value={tab} class="gap-8">
		<div class="flex shadow-[inset_0_-1px_0_var(--border)]">
			<div class="scroll-fade-x min-w-0 [scrollbar-width:none] overflow-x-auto">
				<Tabs.List variant="line" class="shadow-none max-sm:gap-4" aria-label={m.user_sections()}>
					<Tabs.Trigger value="general">{m.general()}</Tabs.Trigger>
					<Tabs.Trigger value="groups"
						>{m.groups()} {@render count(user.userGroups.length)}</Tabs.Trigger
					>
					<Tabs.Trigger value="passkeys"
						>{m.passkeys()} {@render count(passkeys.length)}</Tabs.Trigger
					>
					<Tabs.Trigger value="devices">
						{m.devices()}
						{@render count(sessions.length)}
					</Tabs.Trigger>
					{#if data.features?.customClaims.enabled}
						<Tabs.Trigger value="custom-claims">
							{m.custom_claims()}
							{@render count(user.customClaims.length)}
						</Tabs.Trigger>
					{/if}
				</Tabs.List>
			</div>
		</div>

		<Tabs.Content value="general" class="flex flex-col gap-4">
			<UserForm bind:user {readOnly} />
		</Tabs.Content>

		<Tabs.Content value="groups">
			<SettingsSection title={m.groups()}>
				{#snippet action()}
					{#if !readOnly}
						<Button variant="secondary" size="sm" onclick={() => (groupPickerOpen = true)}>
							<PlusIcon />
							{m.add_to_groups_ellipsis()}
						</Button>
					{/if}
				{/snippet}
				{#if readOnly}
					<p class="text-caption text-fg-muted mb-2 flex items-start gap-1.5">
						<LockIcon class="mt-1 size-3 shrink-0" />
						{m.group_memberships_come_from_ldap()}
					</p>
				{/if}
				<GroupList
					groups={user.userGroups}
					empty={m.not_in_any_group()}
					remove={readOnly
						? undefined
						: {
								label: (group) =>
									m.remove_name_from_group({ name: firstName, group: group.friendlyName }),
								action: removeFromGroup
							}}
				/>
			</SettingsSection>
		</Tabs.Content>

		<Tabs.Content value="passkeys">
			<SettingsSection title={m.passkeys()} description={m.user_passkeys_section_description()}>
				<AdminPasskeyList userId={user.id} {firstName} bind:passkeys />
			</SettingsSection>
		</Tabs.Content>

		<Tabs.Content value="devices">
			<AdminSessionList userId={user.id} {firstName} bind:sessions />
		</Tabs.Content>

		<Tabs.Content value="custom-claims">
			<SettingsSection title={m.custom_claims()} description={m.user_custom_claims_description()}>
				{#if definedFields.length}
					<div class="mb-6 flex flex-col gap-4">
						{#each definedFields as field (field.key)}
							<UserFieldInput
								{field}
								bind:value={() => claimValue(field.key), (v) => setClaimValue(field.key, v)}
								error={fieldError(field, claimValue(field.key))}
							/>
						{/each}
					</div>
				{/if}
				<CustomClaimsInput
					bind:customClaims={user.customClaims}
					excludeKeys={definedKeys}
					bind:freeClaims
				/>
			</SettingsSection>
		</Tabs.Content>
	</HashTabs>
</div>

<LoginCodeDialog bind:user={loginCodeUser} />
<PickerDialog
	bind:open={groupPickerOpen}
	title={m.add_name_to_groups({ name: firstName })}
	searchLabel={m.search_groups()}
	load={(search, signal) =>
		userGroupService
			.list(
				{
					search,
					pagination: { page: 1, limit: 50 },
					sort: { column: 'friendlyName', direction: 'asc' }
				},
				signal
			)
			.then((res) => res.data)}
	exclude={user.userGroups.map((g) => g.id)}
	row={GroupRow}
	confirmLabel={groupsConfirmLabel}
	onConfirm={addToGroups}
/>
