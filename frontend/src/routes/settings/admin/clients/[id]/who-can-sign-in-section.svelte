<script lang="ts">
	import ClientAvatar from '#lib/components/client-avatar.svelte';
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.ts';
	import GroupList from '#lib/components/group-list.svelte';
	import SettingsCard from '#lib/components/settings-card.svelte';
	import { Button } from '@pocket-id/ui/button';
	import * as Field from '@pocket-id/ui/field';
	import * as RadioGroup from '@pocket-id/ui/radio-group';
	import { m } from '#lib/paraglide/messages.js';
	import OidcService from '#lib/services/oidc-service.ts';
	import UserGroupService from '#lib/services/user-group-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import type { ClientWithAllowedUserGroups } from '#lib/types/oidc.type.ts';
	import type { UserGroupMinimal } from '#lib/types/user-group.type.ts';
	import { clickGuard } from '#lib/utils/click-guard-util.ts';
	import { axiosErrorToast } from '#lib/utils/error-util.ts';
	import LockOpenIcon from '~icons/solar/lock-unlocked-bold';
	import PlusIcon from '~icons/solar/add-circle-bold';
	import { toast } from 'svelte-sonner';
	import PickerDialog from '../../user-groups/picker-dialog.svelte';

	type AccessMode = 'all' | 'restricted';

	let { client = $bindable() }: { client: ClientWithAllowedUserGroups } = $props();

	let groupPickerOpen = $state(false);

	const oidcService = new OidcService();
	const userGroupService = new UserGroupService();

	const options = $derived([
		{
			value: 'all',
			title: m.all_users(),
			description: m.anyone_with_an_appname_account_can_sign_in({
				appName: $appConfigStore.appName
			})
		},
		{
			value: 'restricted',
			title: m.selected_groups(),
			description: m.only_members_of_the_groups_below_can_sign_in()
		}
	]);

	async function restrict() {
		try {
			await oidcService.updateClient(client.id, { isGroupRestricted: true });
			client.isGroupRestricted = true;
			toast.success(m.sign_in_access_updated());
		} catch (e) {
			axiosErrorToast(e);
		}
	}

	function unrestrict() {
		openConfirmDialog({
			title: m.allow_all_users_question({ name: client.name }),
			message: m.allow_all_users_consequence({ appName: $appConfigStore.appName }),
			confirm: {
				label: m.allow_all_users(),
				destructive: true,
				icon: LockOpenIcon,
				action: async () => {
					try {
						await oidcService.updateClient(client.id, { isGroupRestricted: false });
						client.allowedUserGroups = [];
						client.isGroupRestricted = false;
						toast.success(m.sign_in_access_updated());
					} catch (e) {
						axiosErrorToast(e);
					}
				}
			}
		});
	}

	// The selection only follows the saved restriction, so a cancelled confirmation leaves it where it was
	function setAccessMode(accessMode: AccessMode) {
		if (accessMode === 'restricted' && !client.isGroupRestricted) {
			restrict();
		} else if (accessMode === 'all' && client.isGroupRestricted) {
			unrestrict();
		}
	}

	// Group changes save at once, and Undo puts the previous groups back
	async function setGroups(groupIds: string[]) {
		client.allowedUserGroups = (
			await oidcService.updateAllowedUserGroups(client.id, groupIds)
		).allowedUserGroups;
	}

	async function allowGroups(groupIds: string[]) {
		await setGroups([...client.allowedUserGroups.map((g) => g.id), ...groupIds]);
		toast.success(m.allowed_groups_updated());
	}

	async function removeGroup(group: { id: string; friendlyName: string }) {
		const before = client.allowedUserGroups.map((g) => g.id);
		const remove = async () => {
			await setGroups(before.filter((id) => id !== group.id));
			toast.success(
				m.group_removed_from_client({ group: group.friendlyName, client: client.name }),
				{
					action: { label: m.undo(), onClick: () => setGroups(before).catch(axiosErrorToast) }
				}
			);
		};

		// Removing the last group lets no one sign in
		if (before.length === 1) {
			openConfirmDialog({
				title: m.remove_last_group_from_client_question({ client: client.name }),
				message: m.remove_last_group_from_client_consequence({ client: client.name }),
				confirm: {
					label: m.remove_group(),
					destructive: true,
					action: () => remove().catch(axiosErrorToast)
				}
			});
		} else {
			await remove().catch(axiosErrorToast);
		}
	}
</script>

{#snippet GroupRow(group: UserGroupMinimal)}
	<ClientAvatar id={group.id} name={group.friendlyName} hasLogo={false} size={24} />
	<span class="text-control text-fg min-w-0 flex-1 truncate font-medium">{group.friendlyName}</span>
	<span class="text-caption text-fg-muted">
		{m.members_count({ count: group.userCount })}
	</span>
{/snippet}

<SettingsCard title={m.who_can_sign_in()}>
	<div class="flex flex-col gap-6 py-4" {@attach clickGuard}>
		<RadioGroup.Root
			class="grid gap-3 sm:grid-cols-2"
			aria-label={m.who_can_sign_in()}
			bind:value={
				() => (client.isGroupRestricted ? 'restricted' : 'all'),
				(value) => setAccessMode(value as AccessMode)
			}
		>
			{#each options as option (option.value)}
				<Field.Label for="access-mode-{option.value}">
					<Field.Field orientation="horizontal">
						<RadioGroup.Item value={option.value} id="access-mode-{option.value}" />
						<Field.Content>
							<Field.Title>{option.title}</Field.Title>
							<Field.Description>{option.description}</Field.Description>
						</Field.Content>
					</Field.Field>
				</Field.Label>
			{/each}
		</RadioGroup.Root>

		{#if client.isGroupRestricted}
			<section aria-labelledby="allowed-groups-heading" class="flex flex-col gap-2">
				<div class="flex items-center justify-between gap-4">
					<h3 id="allowed-groups-heading" class="text-control font-semibold">
						{m.allowed_groups()}
					</h3>
					<Button variant="secondary" size="sm" onclick={() => (groupPickerOpen = true)}>
						<PlusIcon />
						{m.allow_groups_ellipsis()}
					</Button>
				</div>
				<!-- Inside the card the rows line up with its content and the last one needs no hairline above the card's edge -->
				<GroupList
					class="[&>li]:px-0 [&>li:last-child]:border-b-0"
					groups={client.allowedUserGroups}
					empty={m.no_one_can_sign_in_until_you_allow_a_group()}
					remove={{
						label: (group) =>
							m.remove_group_from_client({ group: group.friendlyName, client: client.name }),
						action: removeGroup
					}}
				/>
			</section>
		{/if}
	</div>
</SettingsCard>

<PickerDialog
	bind:open={groupPickerOpen}
	title={m.allow_groups_for_client({ client: client.name })}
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
			.then((res) => res.data)
	}
	exclude={client.allowedUserGroups.map((g) => g.id)}
	row={GroupRow}
	confirmLabel={(n) => (n === 0 ? m.allow_groups() : m.allow_count_groups({ count: n }))}
	onConfirm={allowGroups}
/>
