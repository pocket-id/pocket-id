<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import ListPagination from '#lib/components/list-pagination.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import WebAuthnService from '#lib/services/webauthn-service.ts';
	import type { Paginated } from '#lib/types/list-request.type.ts';
	import type { User } from '#lib/types/user.type.ts';
	import { debounced } from '#lib/utils/debounce-util.ts';
	import { axiosErrorToast } from '#lib/utils/error-util.ts';
	import { latestRequest } from '#lib/utils/latest-request-util.ts';
	import { Button } from '@pocket-id/ui/button';
	import * as InputGroup from '@pocket-id/ui/input-group';
	import { Skeleton } from '@pocket-id/ui/skeleton';
	import { onMount } from 'svelte';
	import ChevronRightIcon from '~icons/solar/alt-arrow-right-linear';
	import SearchIcon from '~icons/solar/magnifier-linear';
	import UserAvatar from '../../users/user-avatar.svelte';

	// count is the number of people without a search, which decides whether a search is worth showing
	let { label, count }: { label: string; count: number } = $props();

	const webauthnService = new WebAuthnService();
	const latestLoad = latestRequest();
	const pageSizes = [10, 20, 50];

	let users = $state<Paginated<User>>();
	let search = $state('');
	let searchInput = $state<HTMLInputElement | null>(null);

	async function load(page = 1, limit = users?.pagination.itemsPerPage ?? pageSizes[0]) {
		try {
			await latestLoad(async (signal) => {
				const listed = await webauthnService.listRemainingUsers(
					{ search: search.trim(), pagination: { page, limit } },
					signal
				);
				// Without a search an empty list means that the last person got their passkey in the meantime, so the step has to catch up
				if (listed.data.length === 0 && !search.trim()) return invalidateAll();
				users = listed;
			});
		} catch (e) {
			axiosErrorToast(e);
		}
	}
	const onSearch = debounced(() => load(), 300);

	onMount(() => load());
</script>

<div class="flex w-full flex-col">
	{#if count > pageSizes[0]}
		<InputGroup.Root class="mb-3 w-full sm:w-75">
			<InputGroup.Input
				bind:ref={searchInput}
				bind:value={search}
				oninput={() => onSearch()}
				placeholder={m.search_users()}
				aria-label={m.search_users()}
				type="search"
			/>
			<InputGroup.Addon><SearchIcon /></InputGroup.Addon>
		</InputGroup.Root>
	{/if}
	<ul aria-label={label} class="flex flex-col divide-y rounded-lg border">
		{#if !users}
			<li class="flex h-(--row-2line) items-center gap-3 px-4">
				<Skeleton class="size-8 rounded-full" />
				<Skeleton class="h-3.5 w-2/5" />
			</li>
		{:else}
			{#each users.data as user (user.id)}
				<li class="group/user">
					<a
						href="/settings/admin/users/{user.id}"
						class="hover:bg-fill-row-hover focus-visible:outline-ring flex min-h-(--row-2line) items-center gap-3 px-4 py-2 transition-colors duration-(--dur-fast) group-first/user:rounded-t-lg group-last/user:rounded-b-lg focus-visible:outline-2 focus-visible:-outline-offset-2"
					>
						<UserAvatar {user} class="size-8" />
						<span class="flex min-w-0 flex-1 flex-col">
							<span class="text-control truncate font-medium">{user.displayName}</span>
							<span class="text-caption text-fg-muted truncate">
								{user.email ?? m.no_email_address()}
							</span>
						</span>
						<ChevronRightIcon class="text-fg-muted size-4 shrink-0 rtl:-scale-x-100" />
					</a>
				</li>
			{:else}
				<li
					class="text-control text-fg-muted flex min-h-(--row-2line) flex-wrap items-center gap-x-3 px-4 wrap-anywhere"
				>
					{m.no_matches_for_query({ query: search.trim() })}
					<Button
						variant="link"
						onclick={() => {
							search = '';
							searchInput?.focus();
							load();
						}}
					>
						{m.clear_search()}
					</Button>
				</li>
			{/each}
		{/if}
	</ul>
	<ListPagination
		pagination={users?.pagination}
		{pageSizes}
		onPageChange={(page) => load(page)}
		onPageSizeChange={(size) => load(1, size)}
	/>
</div>
