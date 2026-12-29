<script lang="ts">
	import { appearance, previewMode } from '#lib/components/appearance/appearance.svelte.ts';
	import Logo from '#lib/components/logo.svelte';
	import { cn } from '@pocket-id/ui/utils';
	import { getAuthPreview } from './auth-util.ts';

	let { class: className }: { class?: string } = $props();

	const preview = getAuthPreview();
	const logoKey = $derived(previewMode.current === 'dark' ? 'logoDark' : 'logoLight');
	// Only a pending upload is drawn from its file, the Logo component already shows the saved logo or the bundled one
	const pendingLogo = $derived(
		preview && appearance.images[logoKey] ? appearance.imageUrl(logoKey) : null
	);
</script>

{#if pendingLogo}
	<img src={pendingLogo} alt="" class={cn('aspect-square object-contain', className)} />
{:else if preview}
	<Logo
		class={cn('text-fg', className)}
		animate={false}
		colorScheme={previewMode.current}
		defaultOnly={appearance.images[logoKey] === null}
	/>
{:else}
	<Logo class={className} animate={false} />
{/if}
