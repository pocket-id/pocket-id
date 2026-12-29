<script lang="ts">
	import { cn } from '@pocket-id/ui/utils';
	import type { Component, Snippet } from 'svelte';
	import CheckIcon from '~icons/solar/check-bold';
	import CrossIcon from '~icons/solar/close-bold';
	import WarningIcon from '~icons/solar/danger-triangle-bold';
	import AuthLogo from './auth-logo.svelte';

	let {
		icon: Icon,
		badge,
		success = false,
		warning = false,
		error = false
	}: {
		// Stands for the step, a step without an icon or a badge ends on the plain divider until it has an outcome
		icon?: Component<{ class?: string }>;
		// Takes the place of the icon, for a step that belongs to an app
		badge?: Snippet;
		success?: boolean;
		warning?: boolean;
		error?: boolean;
	} = $props();

	const outcome = $derived(success || warning || error);
	const glyphClass =
		'transition-motion relative col-start-1 row-start-1 size-8 duration-(--dur-base)';
</script>

<!-- The negative margins mirror the side padding of login-wrapper's column, so the divider reaches the card's edges -->
<div class="mb-6 flex flex-col items-center max-sm:-mx-(--sheet-x) sm:-mx-10" aria-hidden="true">
	<!-- A custom logo can be wide, so it keeps its height and grows sideways -->
	<AuthLogo class="mt-8 mb-6 aspect-auto h-11 w-auto max-w-56 sm:mt-9" />

	{#if Icon || badge || outcome}
		<!-- The badge hangs from the divider, which crosses it at about a quarter of its height -->
		<div class="flex w-full items-start">
			<span class="bg-border mt-5.5 h-px flex-1"></span>
			<!-- Each color has its own layer, so a badge that empties again keeps its color until it is gone -->
			<div
				class="border-border-strong/60 mx-2.5 grid size-20 shrink-0 place-items-center rounded-full border-2 p-1"
			>
				<div
					class="bg-primary-control/8 relative grid size-full place-items-center overflow-hidden rounded-full"
				>
					{#each [{ on: success, fill: 'bg-success-soft' }, { on: warning, fill: 'bg-warning-soft' }, { on: error, fill: 'bg-danger-soft' }] as layer (layer.fill)}
						<div
							class={cn(
								'absolute inset-0 transition-[clip-path] duration-(--dur-slow) ease-(--ease-out)',
								layer.fill,
								layer.on ? '[clip-path:circle(75%)]' : '[clip-path:circle(0%)]'
							)}
						></div>
					{/each}
					<div
						class={cn(
							glyphClass,
							'text-primary-control grid size-10 place-items-center',
							outcome && 'scale-60 opacity-0'
						)}
					>
						{#if badge}
							{@render badge()}
						{:else if Icon}
							<Icon class="size-9" />
						{/if}
					</div>
					{#each [{ on: success, icon: CheckIcon, color: 'text-success-solid' }, { on: warning, icon: WarningIcon, color: 'text-warning-solid' }, { on: error, icon: CrossIcon, color: 'text-danger-solid size-6.5' }] as glyph (glyph.color)}
						<glyph.icon
							class={cn(
								glyphClass,
								glyph.color,
								glyph.on ? 'delay-(--dur-fast)' : 'scale-60 opacity-0'
							)}
						/>
					{/each}
				</div>
			</div>
			<span class="bg-border mt-5.5 h-px flex-1"></span>
		</div>
	{:else}
		<span class="bg-border mb-4 h-px w-full"></span>
	{/if}
</div>
