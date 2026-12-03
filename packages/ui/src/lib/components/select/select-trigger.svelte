<script lang="ts">
	import { Select as SelectPrimitive } from 'bits-ui';
	import { filledFieldClass } from '#lib/components/input/index.js';
	import { cn, type WithoutChild } from '#lib/utils/style.js';
	import ChevronDownIcon from '~icons/solar/alt-arrow-down-linear';

	let {
		ref = $bindable(null),
		class: className,
		children,
		size = 'default',
		variant = 'filled',
		...restProps
	}: WithoutChild<SelectPrimitive.TriggerProps> & {
		size?: 'sm' | 'default';
		// Ghost triggers read as text inside a sentence or a filter row (facet filters, the page size)
		variant?: 'filled' | 'ghost';
	} = $props();
</script>

<SelectPrimitive.Trigger
	bind:ref
	data-slot="select-trigger"
	data-size={size}
	class={cn(
		"text-control flex w-fit min-w-0 items-center justify-between gap-1.5 rounded-sm text-start whitespace-nowrap [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4",
		variant === 'filled'
			? cn(
					filledFieldClass,
					'aria-expanded:bg-fill-selected data-placeholder:text-fg-muted dark:aria-expanded:bg-fill-selected data-[size=default]:h-(--h-md) data-[size=default]:ps-3.5 data-[size=default]:pe-2.5 data-[size=sm]:h-(--h-sm) data-[size=sm]:ps-3 data-[size=sm]:pe-2'
				)
			: 'hover:bg-fill-hover aria-expanded:bg-fill-selected focus-visible:outline-ring h-7 gap-1 rounded-xs ps-2 pe-1.5 transition-colors duration-(--dur-fast) focus-visible:outline-2 focus-visible:outline-offset-2 disabled:cursor-not-allowed disabled:opacity-45',
		className
	)}
	{...restProps}
>
	{@render children?.()}
	<ChevronDownIcon
		class={cn('text-fg-muted pointer-events-none', variant === 'ghost' ? 'size-3' : 'size-3.5')}
	/>
</SelectPrimitive.Trigger>
