<script lang="ts">
	import * as Empty from '#lib/components/empty/index.js';
	import CompassIcon from '~icons/solar/compass-bold-duotone';
	import TriangleAlertIcon from '~icons/solar/danger-triangle-bold-duotone';
	import type { Snippet } from 'svelte';

	let {
		title,
		message,
		notFound = false,
		children
	}: {
		title: string;
		message?: string;
		notFound?: boolean;
		// A way out, such as a button to the start page
		children?: Snippet;
	} = $props();
</script>

<svelte:head>
	<title>{title}</title>
</svelte:head>

<Empty.Root class="mx-auto min-h-[70dvh] items-center justify-center px-4 text-center">
	<Empty.Header class="items-center">
		<Empty.Media variant="icon">
			{#if notFound}
				<CompassIcon />
			{:else}
				<TriangleAlertIcon />
			{/if}
		</Empty.Media>
		<h1 class="font-display text-display-s text-fg">{title}</h1>
		{#if message}
			<Empty.Description class="wrap-anywhere">{message}</Empty.Description>
		{/if}
	</Empty.Header>
	{@render children?.()}
</Empty.Root>
