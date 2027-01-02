<script lang="ts">
	import { page } from '$app/state';
	import { m } from '#lib/paraglide/messages.js';
	import { Button } from '@pocket-id/ui/button';
	import { ErrorPage } from '@pocket-id/ui/error-page';

	let { message, showButton = true }: { message: string; showButton?: boolean } = $props();

	const notFound = $derived(page.status === 404);
</script>

<ErrorPage
	title={notFound ? m.page_not_found_title() : m.something_went_wrong()}
	{message}
	{notFound}
>
	{#if showButton}
		<Button variant="secondary" href="/">{m.go_back_to_home()}</Button>
	{/if}
</ErrorPage>
