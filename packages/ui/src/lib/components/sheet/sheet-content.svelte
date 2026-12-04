<script lang="ts">
	import { Button } from '#lib/components/button/index.js';
	import DialogOverlay from '#lib/components/dialog/dialog-overlay.svelte';
	import { getUiLabels } from '#lib/labels.js';
	import { cn, type WithoutChildrenOrChild } from '#lib/utils/style.js';
	import XIcon from '~icons/solar/close-linear';
	import { Dialog as DialogPrimitive } from 'bits-ui';
	import type { Snippet } from 'svelte';

	let {
		ref = $bindable(null),
		title,
		notice,
		footer,
		class: className,
		children,
		...restProps
	}: WithoutChildrenOrChild<DialogPrimitive.ContentProps> & {
		title: string;
		// Sticky content between the scrolling body and the footer, for a warning that must stay in view while the body scrolls
		notice?: Snippet;
		// Sticky actions under the scrolling body, right-aligned: the ghost Cancel, then the primary
		footer?: Snippet;
		children: Snippet;
	} = $props();

	const labels = getUiLabels();

	const FIELD =
		'input:not([type="hidden"]):not(:disabled), textarea:not(:disabled), [role="combobox"], [role="radio"]';

	// Desktop starts in the first field so people can type right away; phones focus the sheet itself so the keyboard doesn't cover it
	function focusFirstField(event: Event) {
		event.preventDefault();
		const phone = window.matchMedia('(width < 40rem)').matches;
		const field = phone ? null : ref?.querySelector<HTMLElement>(FIELD);
		(field ?? ref)?.focus();
	}
</script>

<DialogPrimitive.Portal>
	<DialogOverlay />
	<!-- Inset from the window like the panel, and a full-height bottom sheet on phones -->
	<DialogPrimitive.Content
		bind:ref
		data-slot="sheet-content"
		class={cn(
			'bg-surface-raised text-fg shadow-overlay transition-motion fixed z-(--z-overlay) flex flex-col overflow-hidden border outline-none [--table-surface:var(--surface-raised)]',
			'inset-x-0 top-2 bottom-0 rounded-t-lg duration-(--dur-slow) data-closed:translate-y-full data-closed:duration-(--dur-base) data-closed:ease-in starting:[translate:0_100%]',
			'sm:inset-y-2 sm:start-auto sm:end-2 sm:w-[min(var(--sheet-w),calc(100%-48px))] sm:rounded-lg sm:data-closed:translate-x-(--slide) sm:data-closed:translate-y-0 sm:data-closed:opacity-0 rtl:sm:data-closed:-translate-x-(--slide) sm:starting:[translate:var(--slide)_0] sm:starting:opacity-0 rtl:sm:starting:[translate:calc(var(--slide)*-1)_0]',
			className
		)}
		onOpenAutoFocus={focusFirstField}
		{...restProps}
	>
		<div class="flex h-14 shrink-0 items-center gap-3 ps-6 pe-4">
			<DialogPrimitive.Title class="text-title text-fg min-w-0 flex-1 truncate">
				{title}
			</DialogPrimitive.Title>
			<DialogPrimitive.Close>
				{#snippet child({ props })}
					<Button {...props} variant="outline" size="icon-xs">
						<XIcon />
						<span class="sr-only">{labels.close()}</span>
					</Button>
				{/snippet}
			</DialogPrimitive.Close>
		</div>
		<div class="scroll-fade-y flex min-h-0 flex-1 flex-col gap-6 overflow-y-auto px-6 pt-2 pb-6">
			{@render children()}
		</div>
		{#if notice}
			<div class="shrink-0 border-t px-6 pt-4">
				{@render notice()}
			</div>
		{/if}
		{#if footer}
			<div
				class={cn('flex h-14 shrink-0 items-center justify-end gap-2 px-6', !notice && 'border-t')}
			>
				{@render footer()}
			</div>
		{/if}
	</DialogPrimitive.Content>
</DialogPrimitive.Portal>
