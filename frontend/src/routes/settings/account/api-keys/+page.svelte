<script lang="ts">
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.ts';
	import DocsLink from '#lib/components/docs-link.svelte';
	import EmptyList from '#lib/components/empty-list.svelte';
	import PageHeader from '#lib/components/page-header.svelte';
	import AdvancedTable from '#lib/components/table/advanced-table.svelte';
	import { Badge } from '@pocket-id/ui/badge';
	import { Button } from '@pocket-id/ui/button';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import ApiKeyService from '#lib/services/api-key-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import userStore from '#lib/stores/user-store.ts';
	import type {
		AdvancedTableColumn,
		CreateAdvancedTableActions
	} from '#lib/types/advanced-table.type.ts';
	import type { ApiKey } from '#lib/types/api-key.type.ts';
	import type { ListRequestOptions } from '#lib/types/list-request.type.ts';
	import { presetLabel } from '#lib/utils/api-key-scopes.ts';
	import { openOnCreateParam } from '#lib/utils/create-param-util.ts';
	import { axiosErrorToast } from '#lib/utils/error-util.ts';
	import ArrowUpRightIcon from '~icons/solar/arrow-right-up-linear';
	import BanIcon from '~icons/solar/forbidden-circle-bold';
	import PencilIcon from '~icons/solar/pen-bold';
	import PlusIcon from '~icons/solar/add-circle-bold';
	import RefreshCcwIcon from '~icons/solar/refresh-bold';
	import { toast } from 'svelte-sonner';
	import ApiKeySheet from './api-key-sheet.svelte';
	import RenewApiKeyDialog from './renew-api-key-dialog.svelte';

	let { data } = $props();

	const apiKeyService = new ApiKeyService();
	const docsUrl = 'https://pocket-id.org/docs/api';
	const DAY = 24 * 60 * 60 * 1000;

	let tableRef = $state<AdvancedTable<ApiKey>>();
	let sheetOpen = $state(false);
	openOnCreateParam(() => (sheetOpen = true));
	let editing = $state<ApiKey | null>(null);
	let renewing = $state<ApiKey | null>(null);
	let empty = $state(data.empty);

	const formatDate = (date: string) =>
		new Date(date).toLocaleDateString(getLocale(), { dateStyle: 'medium' });
	const formatDateTime = (date: string) =>
		new Date(date).toLocaleString(getLocale(), { dateStyle: 'medium', timeStyle: 'short' });

	// Expiry reads as a status only when it needs attention; later dates are plain
	function expiryStatus(key: ApiKey) {
		const expiresAt = new Date(key.expiresAt);
		if (expiresAt.getTime() <= Date.now())
			return { variant: 'warning' as const, label: m.expired() };

		// Count calendar days, since a day across a DST change is not 24 hours long
		const days = Math.round(
			(expiresAt.setHours(0, 0, 0, 0) - new Date().setHours(0, 0, 0, 0)) / DAY
		);
		if (days === 0) return { variant: 'warning' as const, label: m.expires_today() };
		if (days === 1) return { variant: 'warning' as const, label: m.expires_tomorrow() };
		if (days <= 7)
			return { variant: 'warning' as const, label: m.expires_in_days({ count: days }) };
		if (days <= 30) return { variant: 'muted' as const, label: m.expires_in_days({ count: days }) };
		return null;
	}

	// Phones only show the key column, so its expiry and last use move into a line under the name
	function phoneMeta(key: ApiKey) {
		const expiry = expiryStatus(key)?.label ?? m.expires_date({ date: formatDate(key.expiresAt) });
		const lastUsed = key.lastUsedAt
			? m.last_used_date({ date: formatDate(key.lastUsedAt) })
			: undefined;
		return [expiry, lastUsed].filter(Boolean).join(' · ');
	}

	async function fetchKeys(options: ListRequestOptions, signal: AbortSignal) {
		const res = await apiKeyService.list(options, signal);
		empty = res.pagination.totalItems === 0;
		return res;
	}

	const refresh = () => tableRef?.refresh();

	const columns: AdvancedTableColumn<ApiKey>[] = [
		{ label: m.api_key(), column: 'name', sortable: true, cell: KeyCell },
		{
			label: m.permissions(),
			column: 'scopes',
			hideBelow: 520,
			value: (key) => presetLabel(key.scopes, !!$userStore?.isAdmin)
		},
		{ label: m.expires(), column: 'expiresAt', sortable: true, cell: ExpiresCell },
		{
			label: m.last_used(),
			column: 'lastUsedAt',
			sortable: true,
			hideBelow: 760,
			cell: LastUsedCell
		},
		{
			label: m.created(),
			column: 'createdAt',
			sortable: true,
			hidden: true,
			value: (key) => formatDate(key.createdAt)
		}
	];

	const actions: CreateAdvancedTableActions<ApiKey> = (key) => [
		{ label: m.edit_ellipsis(), icon: PencilIcon, onClick: () => (editing = key) },
		{
			label: new Date(key.expiresAt) > new Date() ? m.rotate_ellipsis() : m.renew_ellipsis(),
			icon: RefreshCcwIcon,
			onClick: () => (renewing = key)
		},
		{ label: m.revoke_ellipsis(), icon: BanIcon, variant: 'danger', onClick: revoke }
	];

	function revoke(key: ApiKey) {
		openConfirmDialog({
			title: m.revoke_name_question({ name: key.name }),
			message: m.revoke_api_key_consequence(),
			confirm: {
				label: m.revoke_api_key(),
				destructive: true,
				icon: BanIcon,
				action: async () => {
					try {
						await apiKeyService.revoke(key.id);
						toast.success(m.name_revoked({ name: key.name }));
						await refresh();
					} catch (e) {
						axiosErrorToast(e);
					}
				}
			}
		});
	}
</script>

<svelte:head>
	<title>{m.api_keys()}</title>
</svelte:head>

{#snippet KeyCell({ item }: { item: ApiKey })}
	<div class="flex max-w-(--table-id-max) min-w-0 flex-col">
		<span class="text-control text-fg truncate font-medium">{item.name}</span>
		{#if item.description}
			<span class="text-caption text-fg-muted truncate">{item.description}</span>
		{/if}
		<span class="text-caption text-fg-muted truncate sm:hidden">{phoneMeta(item)}</span>
	</div>
{/snippet}

{#snippet ExpiresCell({ item }: { item: ApiKey })}
	{const status = $derived(expiryStatus(item))}
	{#if status}
		<Badge variant={status.variant} title={formatDate(item.expiresAt)}>{status.label}</Badge>
	{:else}
		<span class="tabular-nums">{formatDate(item.expiresAt)}</span>
	{/if}
	{#if item.previousKeyExpiresAt && new Date(item.previousKeyExpiresAt) > new Date()}
		<span class="text-caption text-fg-muted block">
			{m.old_key_works_until({ date: formatDateTime(item.previousKeyExpiresAt) })}
		</span>
	{/if}
{/snippet}

{#snippet LastUsedCell({ item }: { item: ApiKey })}
	{#if item.lastUsedAt}
		<span class="tabular-nums">{formatDate(item.lastUsedAt)}</span>
	{:else}
		<span class="text-fg-muted">{m.never_used()}</span>
	{/if}
{/snippet}

{#snippet headerDescription()}
	{m.api_keys_page_description({ appName: $appConfigStore.appName })}
	<DocsLink href={docsUrl} />
{/snippet}

<div class="flex flex-col">
	<PageHeader
		title={m.api_keys()}
		breadcrumbs={[{ label: m.my_account(), href: '/settings/account' }]}
		description={empty ? undefined : headerDescription}
	>
		{#snippet actions()}
			{#if !empty}
				<Button onclick={() => (sheetOpen = true)}>
					<PlusIcon />
					{m.create_api_key()}
				</Button>
			{/if}
		{/snippet}
	</PageHeader>

	{#if empty}
		<EmptyList
			columns={[m.api_key(), m.expires()]}
			title={m.create_your_first_api_key()}
			avatar={false}
		>
			{#snippet description()}
				{m.no_api_keys_yet_description({ appName: $appConfigStore.appName })}
			{/snippet}
			{#snippet action()}
				<Button onclick={() => (sheetOpen = true)}>
					<PlusIcon />
					{m.create_api_key()}
				</Button>
				<Button variant="link" class="gap-1" href={docsUrl} target="_blank" rel="noreferrer">
					{m.docs()}
					<ArrowUpRightIcon class="rtl:-scale-x-100" />
				</Button>
			{/snippet}
		</EmptyList>
	{:else}
		<div class="mt-10">
			<AdvancedTable
				id="api-key-list"
				bind:this={tableRef}
				fetchCallback={fetchKeys}
				defaultSort={{ column: 'lastUsedAt', direction: 'desc' }}
				withoutSearch
				{columns}
				{actions}
			/>
		</div>
	{/if}
</div>

<ApiKeySheet
	bind:open={sheetOpen}
	bind:apiKey={editing}
	onSaved={async () => {
		empty = false;
		await refresh();
	}}
/>
<RenewApiKeyDialog bind:apiKey={renewing} onRenewed={refresh} />
