<script lang="ts">
	import { previewMode } from '#lib/components/appearance/appearance.svelte.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { cn } from '@pocket-id/ui/utils';
	import { RadioGroup } from 'bits-ui';
	import MoonIcon from '~icons/solar/moon-linear';
	import SunIcon from '~icons/solar/sun-2-linear';

	let { class: className }: { class?: string } = $props();

	const modes = [
		{ value: 'light', label: m.light(), icon: SunIcon },
		{ value: 'dark', label: m.dark(), icon: MoonIcon }
	] as const;
</script>

<RadioGroup.Root
	aria-label={m.appearance_preview_mode()}
	orientation="horizontal"
	class={cn(
		'bg-surface-raised/90 border-border shadow-thumb flex items-center gap-0.5 rounded-full border p-0.5 backdrop-blur-sm',
		className
	)}
	bind:value={() => previewMode.current, (v) => (previewMode.current = v as 'light' | 'dark')}
>
	{#each modes as option (option.value)}
		<RadioGroup.Item
			value={option.value}
			aria-label={option.label}
			title={option.label}
			class="text-fg-muted hover:text-fg data-checked:bg-fill-selected data-checked:text-fg focus-visible:outline-ring grid size-7 place-items-center rounded-full transition-colors duration-(--dur-fast) focus-visible:outline-2 focus-visible:outline-offset-1"
		>
			<option.icon class="size-3.5" />
		</RadioGroup.Item>
	{/each}
</RadioGroup.Root>
