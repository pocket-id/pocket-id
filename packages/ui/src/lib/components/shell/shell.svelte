<script lang="ts">
	import { reducedMotion, type Layout } from '#lib/components/appearance/index.js';
	import { cn } from '#lib/utils/style.js';
	import type { Component } from 'svelte';
	import Backdrop from './backdrop.svelte';
	import Classic from './classic.svelte';
	import Sidebar from './sidebar.svelte';
	import TopBar from './top-bar.svelte';
	import type { ShellProps } from './types.js';

	let {
		layout,
		wide = false,
		children,
		...shell
	}: ShellProps & {
		layout: Layout;
		// List pages run gutter to gutter, the other pages keep the centered column
		wide?: boolean;
	} = $props();

	const layouts: Record<Layout, Component<ShellProps>> = {
		backdrop: Backdrop,
		sidebar: Sidebar,
		'top-bar': TopBar,
		classic: Classic
	};
	const Frame = $derived(layouts[layout]);

	let main: HTMLElement;

	// Crossfades to the next page, where only the content region changes, so the shell never moves
	// Return the result from onNavigate, which swaps the page once it resolves, and pass the navigation's own completion
	export function crossfade(complete: Promise<void>) {
		if (!document.startViewTransition || reducedMotion.current) return;
		return new Promise<void>((resolve) => {
			// The outgoing column fades out where it was instead of at the new page's scroll position
			main.style.viewTransitionName = 'shell-content-old';
			document.startViewTransition(async () => {
				main.style.viewTransitionName = '';
				resolve();
				await complete;
			});
		});
	}
</script>

<Frame {...shell}>
	<main
		bind:this={main}
		class={cn(
			'shell-content mx-auto flex w-full flex-col gap-4 px-4 pt-6 pb-[calc(--spacing(20)+env(safe-area-inset-bottom))] sm:px-8 sm:pt-10 xl:px-10',
			!wide && 'max-w-[calc(var(--col-content)+5rem)]'
		)}
	>
		{@render children()}
	</main>
</Frame>
