<script lang="ts">
	import { previewClass } from '#lib/components/appearance/appearance.svelte.ts';
	import { cn } from '@pocket-id/ui/utils';
	import type { Snippet } from 'svelte';
	import PreviewModeSwitch from './preview-mode-switch.svelte';

	let {
		stageClass,
		class: className,
		children
	}: {
		stageClass?: string;
		class?: string;
		children: Snippet;
	} = $props();
</script>

<!-- The preview follows a tall column of controls, so what they change stays in view -->
<figure
	class={cn(
		'border-border bg-surface relative min-w-0 self-start overflow-hidden rounded-xl border lg:sticky lg:top-[calc(var(--clear-top)+var(--spacing)*8)]',
		className
	)}
>
	<!-- The bottom padding keeps the content clear of the mode switch floating in the corner -->
	<div
		inert
		class={cn(
			previewClass(),
			'bg-surface-sunken grid min-h-60 place-items-center px-5 pt-5 pb-14 sm:px-8 sm:pt-8 sm:pb-14',
			stageClass
		)}
	>
		{@render children()}
	</div>
	<PreviewModeSwitch class="absolute end-3 bottom-3" />
</figure>
