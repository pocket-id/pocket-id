<script lang="ts" module>
	import type { Component } from 'svelte';

	export type MenuAction<T = void> = {
		label: string;
		icon?: Component;
		variant?: 'danger';
		// Opens the page in a new tab instead of running onClick
		href?: string;
		onClick?: (item: T) => void;
		hidden?: boolean;
		disabled?: boolean;
	};
</script>

<script lang="ts" generics="T = void">
	import {
		buttonVariants,
		type ButtonSize,
		type ButtonVariant
	} from '#lib/components/button/index.js';
	import * as DropdownMenu from '#lib/components/dropdown-menu/index.js';
	import EllipsisIcon from '~icons/solar/menu-dots-bold';

	let {
		item,
		actions,
		label,
		variant = 'ghost',
		size = 'icon'
	}: {
		// What the actions receive when they run
		item?: T;
		actions: MenuAction<T>[];
		label: string;
		variant?: ButtonVariant;
		size?: ButtonSize;
	} = $props();

	let visibleActions = $derived(actions.filter((a) => !a.hidden));
</script>

{#if visibleActions.length > 0}
	<DropdownMenu.Root>
		<DropdownMenu.Trigger class={buttonVariants({ variant, size })}>
			<EllipsisIcon class="size-4" />
			<span class="sr-only">{label}</span>
		</DropdownMenu.Trigger>
		<DropdownMenu.Content align="end">
			{#each visibleActions as action, i (action.label)}
				{#snippet content()}
					{#if action.icon}<action.icon />{/if}
					{action.label}
				{/snippet}
				{#if action.variant === 'danger' && i > 0 && visibleActions[i - 1].variant !== 'danger'}
					<DropdownMenu.Separator />
				{/if}
				<DropdownMenu.Item
					onclick={() => action.onClick?.(item as T)}
					disabled={action.disabled}
					variant={action.variant === 'danger' ? 'destructive' : 'default'}
				>
					{#snippet child({ props })}
						{#if action.href}
							<a {...props} href={action.href} target="_blank" rel="noopener noreferrer">
								{@render content()}
							</a>
						{:else}
							<div {...props}>{@render content()}</div>
						{/if}
					{/snippet}
				</DropdownMenu.Item>
			{/each}
		</DropdownMenu.Content>
	</DropdownMenu.Root>
{/if}
