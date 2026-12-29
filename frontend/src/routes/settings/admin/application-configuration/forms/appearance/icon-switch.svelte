<script lang="ts" generics="T extends string">
	import { cn } from '@pocket-id/ui/utils';
	import { RadioGroup } from 'bits-ui';
	import type { Component } from 'svelte';

	let {
		label,
		options,
		value = $bindable(),
		class: className
	}: {
		label: string;
		options: readonly { value: T; label: string; icon: Component<{ class?: string }> }[];
		value: T;
		class?: string;
	} = $props();
</script>

<RadioGroup.Root
	aria-label={label}
	orientation="horizontal"
	class={cn(
		'bg-surface-raised/90 border-border shadow-thumb flex items-center gap-0.5 rounded-full border p-0.5 backdrop-blur-sm',
		className
	)}
	bind:value={() => value, (v) => (value = v as T)}
>
	{#each options as option (option.value)}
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
