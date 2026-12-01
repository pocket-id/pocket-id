<script lang="ts">
	import { DropdownMenu as DropdownMenuPrimitive } from 'bits-ui';
	import { cn } from '#lib/utils/style.js';
	import DropdownMenuPortal from './dropdown-menu-portal.svelte';

	let {
		ref = $bindable(null),
		class: className,
		...restProps
	}: DropdownMenuPrimitive.SubContentProps = $props();
</script>

<!-- The parent menu's backdrop blur and scroll container would otherwise clip the submenu -->
<DropdownMenuPortal>
	<DropdownMenuPrimitive.SubContent
		bind:ref
		data-slot="dropdown-menu-sub-content"
		class={cn(
			'text-fg shadow-popover bg-surface-raised/72 border-fg/6 dark:border-fg/10 [@media(prefers-reduced-transparency:reduce)]:bg-surface-raised! transition-motion z-(--z-popover) w-auto min-w-50 origin-(--bits-menu-content-transform-origin) rounded-md border p-1 backdrop-blur-[40px] backdrop-saturate-150 duration-(--dur-base) outline-none data-closed:pointer-events-none data-closed:opacity-0 data-closed:duration-(--dur-fast) data-closed:ease-in starting:[scale:var(--pop-scale)] starting:opacity-0 [@media(prefers-reduced-transparency:reduce)]:backdrop-filter-none!',
			className
		)}
		{...restProps}
	/>
</DropdownMenuPortal>
