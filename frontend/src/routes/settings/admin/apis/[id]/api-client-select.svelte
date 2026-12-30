<script lang="ts">
	import SearchableSelect from '#lib/components/form/searchable-select.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import OidcService from '#lib/services/oidc-service.ts';
	import { debounced } from '#lib/utils/debounce-util.ts';
	import { latestRequest } from '#lib/utils/latest-request-util.ts';
	import { onMount, untrack } from 'svelte';

	let {
		clientId = $bindable(),
		savedClient,
		...triggerProps
	}: {
		clientId: string | null;
		// Names the saved client while it isn't among the search results
		savedClient?: { id: string; name: string };
		id?: string;
		'aria-describedby'?: string;
	} = $props();

	const oidcService = new OidcService();
	const latestSearch = latestRequest();

	let results = $state<{ id: string; name: string }[]>([]);
	let isLoading = $state(false);

	// Remembers the clients that were picked, because the search results may no longer include the selected one
	let known = $state(untrack(() => (savedClient ? [savedClient] : [])));
	const selected = $derived(known.find((client) => client.id === clientId));

	const items = $derived([
		{ value: '', label: m.none() },
		...(selected && !results.some((client) => client.id === selected.id) ? [selected] : []).map(
			toItem
		),
		...results.map(toItem)
	]);

	function toItem(client: { id: string; name: string }) {
		return { value: client.id, label: client.name };
	}

	// Public clients can't exchange tokens, because they have no secret to prove who they are
	function search(query?: string) {
		return latestSearch(async (signal) => {
			results = (
				await oidcService.listClients(
					{
						search: query,
						pagination: { page: 1, limit: 20 },
						sort: { column: 'name', direction: 'asc' },
						filters: { isPublic: [false] }
					},
					signal
				)
			).data;
		});
	}
	const onSearch = debounced(search, 300, (loading) => (isLoading = loading));

	onMount(search);
</script>

<SearchableSelect
	{...triggerProps}
	class="h-(--h-sm) w-60 max-w-full"
	{items}
	value={clientId ?? ''}
	{isLoading}
	oninput={(e) => onSearch(e.currentTarget.value)}
	onSelect={(id) => {
		known.push(...results.filter((client) => client.id === id));
		clientId = id || null;
	}}
/>
