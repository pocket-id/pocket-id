<script lang="ts">
	import { cn } from '@pocket-id/ui/utils';
	import KeyIcon from '~icons/solar/key-minimalistic-bold-duotone';

	let { name, class: className }: { name?: string; class?: string } = $props();

	// The name ends up in a URL, so anything that isn't a plain icon name shows the default key
	const valid = $derived(!!name && /^[a-z0-9-]+$/.test(name));
</script>

{#if valid}
	<!-- A mask keeps the duotone opacity while the icon takes the text color like the bundled ones -->
	<span
		aria-hidden="true"
		class={cn('inline-block size-4 bg-current', className)}
		style:mask="url(/scope-icons/{name}.svg) center / contain no-repeat"
	></span>
{:else}
	<KeyIcon class={className} />
{/if}
