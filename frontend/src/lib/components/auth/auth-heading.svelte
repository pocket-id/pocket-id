<script lang="ts">
	import type { Snippet } from 'svelte';

	// A failure replaces the subtitle in the same muted text, because the tile above already turns red
	let { title, children }: { title: string | Snippet; children?: Snippet } = $props();
</script>

<h1
	class="font-display text-display-m sm:text-display-l sm:in-data-login-widget:text-display-m mb-2 wrap-anywhere in-data-login-widget:text-center"
>
	{#if typeof title === 'string'}
		{title}
	{:else}
		{@render title()}
	{/if}
</h1>
<p
	class="text-body-l text-fg-muted in-data-login-widget:text-body mb-6 wrap-anywhere in-data-login-widget:text-center"
	aria-live="polite"
>
	{@render children?.()}
</p>
