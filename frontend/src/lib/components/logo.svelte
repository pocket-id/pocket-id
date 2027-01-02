<script lang="ts">
	import { cachedApplicationLogo } from '#lib/utils/cached-asset-util.ts';
	import { Logo } from '@pocket-id/ui/logo';
	import { cn } from '@pocket-id/ui/utils';
	import { mode } from 'mode-watcher';
	import type { ComponentProps } from 'svelte';

	let {
		class: className,
		defaultOnly = false,
		colorScheme,
		...restProps
	}: Omit<ComponentProps<typeof Logo>, 'src'> & {
		defaultOnly?: boolean;
		// The scheme of the surface the logo sits on, where it differs from the page's own
		colorScheme?: 'light' | 'dark';
	} = $props();

	const light = $derived((colorScheme ?? mode.current) === 'light');
</script>

<Logo
	src={defaultOnly ? undefined : cachedApplicationLogo.getUrl(light)}
	class={cn(colorScheme && (light ? 'text-black' : 'text-white'), className)}
	{...restProps}
/>
