<script lang="ts" module>
	// One uppercase letter, or the initials of the first two words of a multi-word name, never mixed case
	export function monogram(name: string) {
		const initials = name
			.trim()
			.split(/\s+/)
			.map((word) => word.match(/[\p{L}\p{N}]/u)?.[0].toUpperCase())
			.filter(Boolean);
		return initials.slice(0, 2).join('') || '?';
	}

	const sizeClasses = {
		20: 'size-5 rounded-tile-5 text-[10px]',
		24: 'size-6 rounded-tile-6 text-[11px]',
		32: 'size-8 rounded-tile-8 text-[13px]',
		40: 'size-10 rounded-tile-8 text-[17px]',
		48: 'size-12 rounded-tile-10 text-[19px]',
		56: 'size-14 rounded-md text-[22px]'
	};
</script>

<script lang="ts">
	import { getUiLabels } from '#lib/labels.js';
	import { cn } from '#lib/utils/style.js';
	import type { Component } from 'svelte';

	const labels = getUiLabels();

	// A square tile for an app or a service, because circles are people
	let {
		name,
		src,
		cover = false,
		icon: Icon,
		size = 32
	}: {
		name: string;
		// The logo, without one the tile shows the icon or the name's initials
		src?: string;
		// Lets the image fill the tile, for avatars that bring their own background
		cover?: boolean;
		icon?: Component<{ class?: string }>;
		size?: keyof typeof sizeClasses;
	} = $props();

	const letters = $derived(monogram(name));

	// A broken logo falls back to the monogram until the logo URL changes
	let failed = $state(false);
	$effect(() => {
		void src;
		failed = false;
	});
</script>

{#if src && !failed}
	<span
		class={cn(
			'bg-surface-raised inset-ring-border inline-grid shrink-0 place-items-center overflow-hidden inset-ring',
			sizeClasses[size]
		)}
	>
		<!-- A logo on another site's server doesn't need to tell that server where it is shown -->
		<img
			{src}
			loading="lazy"
			referrerpolicy="no-referrer"
			alt={labels.nameLogo({ name })}
			class={cover ? 'size-full object-cover' : 'size-[70%] object-contain'}
			onerror={() => (failed = true)}
		/>
	</span>
{:else}
	<!-- A single narrow capital reads as a stroke in a square, so it is set larger, and two initials are set smaller so they fit -->
	<span
		aria-hidden="true"
		class={cn(
			'bg-fill-muted text-fg-muted inset-ring-border inline-grid shrink-0 place-items-center leading-none font-medium inset-ring select-none',
			sizeClasses[size]
		)}
	>
		{#if Icon}
			<Icon class="size-[55%]" />
		{:else}
			<span
				class={cn(/^[IJ1]$/.test(letters) && 'text-[1.2em]', letters.length > 1 && 'text-[0.86em]')}
			>
				{letters}
			</span>
		{/if}
	</span>
{/if}
