<script lang="ts" module>
	import type { Component } from 'svelte';

	// Something that needs attention, such as an account task or a warning about the instance
	export type BannerItem = {
		tone: 'info' | 'warning' | 'destructive';
		title: string;
		description: string;
		docsHref?: string;
		icon?: Component;
		action?: { label: string; run: () => Promise<void> };
		onDismiss?: () => void;
	};
</script>

<script lang="ts">
	import { DocsLink } from '#lib/components/docs-link/index.js';
	import { Button } from '#lib/components/button/index.js';
	import { getUiLabels } from '#lib/labels.js';
	import { cn } from '#lib/utils/style.js';
	import ChevronDownIcon from '~icons/solar/alt-arrow-down-linear';
	import TriangleAlertIcon from '~icons/solar/danger-triangle-bold-duotone';

	const labels = getUiLabels();

	let { items }: { items: BannerItem[] } = $props();

	// Feeds the tone's colors to the `--tone-*` variables, like the Alert primitive does
	const toneVars: Record<BannerItem['tone'], string> = {
		// Info drops the border and fills with a muted surface, so it doesn't read as part of the card grid next to it
		info: '[--tone-border:transparent] [--tone-soft:var(--fill-muted)] [--tone-solid:var(--info-solid)]',
		warning:
			'[--tone-border:var(--warning-border)] [--tone-soft:var(--warning-soft)] [--tone-solid:var(--warning-solid)]',
		destructive:
			'[--tone-border:var(--danger-border)] [--tone-soft:var(--danger-soft)] [--tone-solid:var(--danger-solid)]'
	};

	// The banner takes the color of its most severe item
	const tone = $derived(
		(['destructive', 'warning', 'info'] as const).find((t) => items.some((i) => i.tone === t))
	);

	// Blocking items never hide behind a click, so a list holding one stays open
	const blocking = $derived(tone === 'destructive');
	let open = $state(false);
</script>

{#snippet row(item: BannerItem)}
	{const Icon = $derived(item.icon ?? TriangleAlertIcon)}
	<!-- The minimum height matches a row with an action button, so rows without one line up with it -->
	<div
		class={cn(
			'flex min-h-[calc(var(--h-sm)+--spacing(4))] flex-wrap items-center gap-x-3 gap-y-2 px-3 py-2',
			toneVars[item.tone]
		)}
	>
		<!-- The icon sits on the first line of text, while the block as a whole stays centered next to the buttons -->
		<div class="flex min-w-0 flex-1 basis-60 items-start gap-3">
			<Icon class="mt-0.5 size-4 shrink-0 text-(--tone-solid)" />
			<p class="min-w-0 flex-1">
				<span class="font-medium">{item.title}</span>
				<span class="text-fg-muted">{item.description}</span>
				{#if item.docsHref}
					<DocsLink href={item.docsHref} />
				{/if}
			</p>
		</div>
		{#if item.action || item.onDismiss}
			<div class="flex items-center gap-1 max-sm:ms-7">
				{#if item.onDismiss}
					<Button variant="ghost" size="sm" class="text-fg-muted" onclick={item.onDismiss}>
						{labels.dismiss()}
					</Button>
				{/if}
				{#if item.action}
					<Button variant="secondary" size="sm" usePromiseLoading onclick={item.action.run}>
						{item.action.label}
					</Button>
				{/if}
			</div>
		{/if}
	</div>
{/snippet}

{#snippet count()}
	<TriangleAlertIcon class="size-4 shrink-0 text-(--tone-solid)" />
	<span class="min-w-0 flex-1 font-medium">
		{labels.thingsNeedYourAttention({ count: items.length })}
	</span>
{/snippet}

<!-- A single item shows in full, while several fold into one line that counts them and opens into the list -->
{#if tone}
	<div
		role="status"
		class={cn(
			'text-control text-fg flex flex-col gap-1 rounded-md bg-(--tone-soft) shadow-[inset_0_0_0_1px_var(--tone-border)]',
			items.length > 1 && 'p-1',
			toneVars[tone]
		)}
	>
		{#if items.length === 1}
			{@render row(items[0])}
		{:else}
			{#if blocking}
				<p class="flex items-center gap-3 px-3 py-2">{@render count()}</p>
			{:else}
				<button
					type="button"
					class="flex w-full items-center gap-3 px-3 py-2 text-start"
					aria-expanded={open}
					onclick={() => (open = !open)}
				>
					{@render count()}
					<span class="text-fg-muted flex items-center gap-1">
						{open ? labels.hide() : labels.show()}
						<ChevronDownIcon class={cn('size-4 transition-transform', open && 'rotate-180')} />
					</span>
				</button>
			{/if}
			{#if open || blocking}
				<div class="bg-surface divide-y rounded-[calc(var(--radius-md)-4px)]">
					{#each items as item (item.title)}
						{@render row(item)}
					{/each}
				</div>
			{/if}
		{/if}
	</div>
{/if}
