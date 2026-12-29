<script lang="ts">
	import Logo from '#lib/components/logo.svelte';
	import { cn } from '@pocket-id/ui/utils';
	import type { Component } from 'svelte';
	import CheckIcon from '~icons/solar/check-bold';
	import CrossIcon from '~icons/solar/close-bold';
	import WarningIcon from '~icons/solar/danger-triangle-bold';
	import { getLoginWidget } from './auth-util.ts';
	import LoginWidgetHeader from './login-widget-header.svelte';

	let {
		success = false,
		warning = false,
		error = false,
		icon
	}: {
		success?: boolean;
		warning?: boolean;
		error?: boolean;
		// Stands for the step in the login widget, the tile itself always shows the logo
		icon?: Component<{ class?: string }>;
	} = $props();

	const widget = getLoginWidget();

	const outcome = $derived(success || warning || error);
</script>

{#if widget()}
	<LoginWidgetHeader {icon} {success} {warning} {error} />
{:else}
	<!-- An outcome ends on the same colored box as the authorize tiles: the color floods out from the middle while the logo gives way to the glyph -->
	<!-- Each color has its own layer, so a box that empties again keeps its color until it is gone -->
	<div
		class="bg-surface-raised inset-ring-border relative mb-6 grid size-14 shrink-0 place-items-center rounded-md inset-ring"
		aria-hidden="true"
	>
		{#each [{ on: success, fill: 'bg-success-soft' }, { on: warning, fill: 'bg-warning-soft' }, { on: error, fill: 'bg-danger-soft' }] as layer (layer.fill)}
			<div
				class={cn(
					'absolute inset-0 rounded-[inherit] transition-[clip-path] duration-(--dur-slow) ease-(--ease-out)',
					layer.fill,
					layer.on ? '[clip-path:circle(75%)]' : '[clip-path:circle(0%)]'
				)}
			></div>
		{/each}
		<Logo
			class={cn(
				'transition-motion relative col-start-1 row-start-1 size-8 duration-(--dur-base)',
				outcome && 'scale-60 opacity-0'
			)}
			animate={false}
		/>
		<CheckIcon
			class={cn(
				'text-success-solid transition-motion relative col-start-1 row-start-1 size-7 duration-(--dur-base)',
				success ? 'delay-(--dur-fast)' : 'scale-60 opacity-0'
			)}
		/>
		<WarningIcon
			class={cn(
				'text-warning-solid transition-motion relative col-start-1 row-start-1 size-7 duration-(--dur-base)',
				warning ? 'delay-(--dur-fast)' : 'scale-60 opacity-0'
			)}
		/>
		<CrossIcon
			class={cn(
				'text-danger-solid transition-motion relative col-start-1 row-start-1 size-5.5 duration-(--dur-base)',
				error ? 'delay-(--dur-fast)' : 'scale-60 opacity-0'
			)}
		/>
	</div>
{/if}
