<script lang="ts">
	import { cachedBackgroundImage } from '#lib/utils/cached-asset-util.ts';
	import { cn } from '@pocket-id/ui/utils';
	import { PersistedState } from 'runed';
	import PhoneNav from '../phone-nav.svelte';
	import AppSidebar from './app-sidebar.svelte';
	import type { ShellProps } from './registry.ts';

	let { groups, versionInformation, showUpdate, children }: ShellProps = $props();

	const collapsed = new PersistedState('sidebar-collapsed', false);
	let loaded = $state(false);
	let failed = $state(false);

	// The page's scrollbar is drawn in the photo beside the content card, where a native one would need space of its own
	let scrollY = $state(0);
	let viewportHeight = $state(0);
	let scrollHeight = $state(0);
	let trackHeight = $state(0);
	let drag = $state<{ y: number; scrollY: number } | null>(null);

	$effect(() => {
		const observer = new ResizeObserver(
			() => (scrollHeight = document.documentElement.scrollHeight)
		);
		observer.observe(document.documentElement);
		return () => observer.disconnect();
	});

	const thumb = $derived.by(() => {
		const scrollable = scrollHeight - viewportHeight;
		if (scrollable < 1) return null;
		const height = Math.max(32, (trackHeight * viewportHeight) / scrollHeight);
		// The overscroll bounce reports positions past either end, which must not push the thumb out of its track
		const progress = Math.min(1, Math.max(0, scrollY / scrollable));
		return {
			height,
			top: (trackHeight - height) * progress,
			ratio: scrollable / (trackHeight - height)
		};
	});
</script>

<svelte:window bind:scrollY bind:innerHeight={viewportHeight} />

<!-- The isolated stacking context keeps the fixed photo above the body background but below the cards -->
<div class="backdrop relative isolate flex min-h-dvh gap-2 sm:p-2">
	{#if !failed}
		<img
			src={cachedBackgroundImage.getUrl()}
			alt=""
			class={cn(
				'pointer-events-none fixed inset-0 -z-10 hidden size-full object-cover opacity-0 transition-opacity duration-(--dur-slow) ease-in-out sm:block dark:brightness-[0.55]',
				loaded && 'opacity-100'
			)}
			onload={() => (loaded = true)}
			onerror={() => (failed = true)}
		/>
	{/if}
	<AppSidebar
		{groups}
		{versionInformation}
		{showUpdate}
		bind:collapsed={collapsed.current}
		class="bg-sidebar/60 top-2 h-[calc(100dvh-1rem)] rounded-2xl backdrop-blur-[34px] backdrop-saturate-150"
	/>
	<div class="bg-surface flex min-w-0 flex-1 flex-col sm:rounded-2xl sm:shadow-(--card-shadow)">
		<PhoneNav
			{groups}
			version="Pocket ID {versionInformation.currentVersion}"
			newestVersion={showUpdate ? versionInformation.newestVersion : null}
		/>
		{@render children()}
	</div>
	<div
		bind:clientHeight={trackHeight}
		aria-hidden="true"
		class="pointer-events-none fixed inset-y-2 right-0 hidden w-2 sm:block"
	>
		{#if thumb}
			<!-- The thumb only serves the pointer, since the keyboard and assistive technology scroll the page itself -->
			<!-- svelte-ignore a11y_no_static_element_interactions -->
			<div
				class={cn(
					'after:bg-fg/50 hover:after:bg-fg/70 pointer-events-auto absolute inset-x-0 touch-none after:absolute after:inset-x-0.5 after:inset-y-0 after:rounded-full after:transition-colors after:duration-(--dur-fast)',
					drag && 'after:bg-fg/70'
				)}
				style:top="{thumb.top}px"
				style:height="{thumb.height}px"
				onpointerdown={(e) => {
					if (e.button !== 0) return;
					// Stops the drag from selecting text, and capture keeps the move events coming when the pointer leaves the thumb
					e.preventDefault();
					e.currentTarget.setPointerCapture(e.pointerId);
					drag = { y: e.clientY, scrollY };
				}}
				onpointermove={(e) => {
					if (drag && thumb) {
						window.scrollTo({
							top: drag.scrollY + (e.clientY - drag.y) * thumb.ratio,
							behavior: 'instant'
						});
					}
				}}
				onpointerup={() => (drag = null)}
				onpointercancel={() => (drag = null)}
			></div>
		{/if}
	</div>
</div>

<style>
	/* The body carries the shell color so the overscroll bounce reveals it instead of the canvas */
	:global(body:has(.backdrop)) {
		background: var(--shell-bg);
	}

	@media (width >= 40rem) {
		:global(html:has(.backdrop .settings-content)) {
			scrollbar-width: none;
		}
	}

	.backdrop {
		--card-shadow: 0 0 0 1px rgb(0 0 0 / 0.06), 0 24px 48px -12px rgb(0 0 0 / 0.25);
		--glass-shadow: 0 0 0 1px rgb(255 255 255 / 0.5), 0 16px 40px -16px rgb(0 0 0 / 0.2);
	}

	:global(.dark) .backdrop {
		--card-shadow: 0 0 0 1px rgb(255 255 255 / 0.08), 0 24px 48px -12px #000000;
		--glass-shadow: 0 0 0 1px rgb(255 255 255 / 0.08), 0 16px 40px -16px #000000;
	}

	/* Outranks the sidebar's hairline, and the fills turn translucent so the glass shows through them */
	/* Muted text and icons move towards the foreground because the photo behind the glass eats their contrast */
	.backdrop :global([data-slot='app-sidebar']) {
		--fg-muted: color-mix(in oklab, var(--fg) 75%, var(--sidebar));
		--fill-hover: rgb(0 0 0 / 0.05);
		--fill-muted: rgb(0 0 0 / 0.05);
		--fill-selected: rgb(0 0 0 / 0.08);
		--border: rgb(0 0 0 / 0.08);
		box-shadow: var(--glass-shadow);
	}

	:global(.dark) .backdrop :global([data-slot='app-sidebar']) {
		--fill-hover: rgb(255 255 255 / 0.07);
		--fill-muted: rgb(255 255 255 / 0.07);
		--fill-selected: rgb(255 255 255 / 0.11);
		--border: rgb(255 255 255 / 0.08);
	}
</style>
