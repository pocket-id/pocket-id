<script lang="ts">
	import Logo from '#lib/components/logo.svelte';
	import { AuthTile } from '@pocket-id/ui/auth';
	import type { ComponentProps } from 'svelte';

	let outcome: Omit<ComponentProps<typeof AuthTile>, 'logo'> = $props();
</script>

<AuthTile {...outcome}>
	{#snippet logo(className)}
		<Logo class={className} animate={false} />
	{/snippet}
</AuthTile>
