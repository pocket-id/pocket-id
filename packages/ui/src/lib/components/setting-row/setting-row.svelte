<script lang="ts">
	import { EnvOverrideLock } from '#lib/components/env-override-lock/index.js';
	import { Button } from '#lib/components/button/index.js';
	import * as Tooltip from '#lib/components/tooltip/index.js';
	import { getUiLabels } from '#lib/labels.js';
	import { cn, cssMs } from '#lib/utils/style.js';
	import HintIcon from '~icons/solar/lightbulb-minimalistic-bold-duotone';
	import WarningIcon from '~icons/solar/danger-triangle-bold-duotone';
	import RotateCcwIcon from '~icons/solar/restart-bold';
	import { tick, type Component, type Snippet } from 'svelte';
	import { cubicOut } from 'svelte/easing';

	type ControlProps = { id: string; 'aria-describedby': string | undefined };

	const labels = getUiLabels();

	let {
		title,
		description,
		icon: Icon,
		disabledReason,
		consequence,
		risk = false,
		changed = false,
		envOverride = false,
		stacked = false,
		onReset,
		control,
		nested
	}: {
		title: string;
		description?: string | Snippet;
		icon?: Component;
		// Dims a dependent row; the reason ("Requires Allow sign-ups") is announced with the control, which the caller disables
		disabledReason?: string;
		consequence?: string;
		// Marks the consequence as a security risk, shown with a warning sign instead of an info icon
		risk?: boolean;
		changed?: boolean;
		// Makes the control read-only and marks it as set by an environment variable
		envOverride?: boolean;
		// Puts the control under the text, for controls too wide to sit beside it
		stacked?: boolean;
		onReset?: () => void;
		// Spread the props on the control so the title labels it; leave `id` off for action buttons, whose own text is their name
		control: Snippet<[ControlProps]>;
		// Settings that only apply while this one is on, shown inside the row so they read as part of it
		nested?: Snippet;
	} = $props();

	const uid = $props.id();
	const controlId = `${uid}-control`;
	let controlContainer = $state<HTMLElement>();

	const describedBy = $derived(
		[
			description && `${uid}-desc`,
			consequence && `${uid}-consequence`,
			disabledReason && `${uid}-reason`,
			changed && `${uid}-changed`
		]
			.filter(Boolean)
			.join(' ') || undefined
	);

	// Nested settings and the note open their space first and fade in behind it, so the rows below glide instead of jumping
	function reveal(node: HTMLElement) {
		const height = node.offsetHeight;
		return {
			duration: cssMs('--dur-slow'),
			easing: cubicOut,
			css: (t: number) => `overflow: hidden; height: ${t * height}px; opacity: ${t * t}`
		};
	}

	async function reset() {
		onReset?.();
		// The reset button leaves with the changed state, so focus moves to the control it reset
		await tick();
		controlContainer?.querySelector<HTMLElement>('button, input, textarea, [tabindex]')?.focus();
	}
</script>

<div
	class={cn(
		'flex min-h-[68px] items-center gap-4 py-4 shadow-[inset_0_-1px_0_var(--border)] transition-opacity duration-(--dur-base) ease-out last:shadow-none max-sm:items-start',
		stacked && 'items-start',
		disabledReason && 'opacity-45'
	)}
>
	{#if Icon}
		<span
			aria-hidden="true"
			class="bg-surface text-fg grid size-9 shrink-0 place-items-center self-start rounded-full shadow-[inset_0_0_0_1px_var(--border)]"
		>
			<Icon class="size-[18px]" />
		</span>
	{/if}
	<div class="flex min-w-0 flex-1 flex-col">
		<div class="flex min-w-0 flex-1 flex-wrap items-center gap-x-4 gap-y-3 max-sm:items-start">
			<div class="flex min-w-0 flex-1 flex-col gap-0.5">
				<div class="flex items-center gap-1">
					<label for={controlId} class="text-heading text-fg">
						{title}
						{#if changed}
							<span class="bg-fg ms-1.5 inline-block size-1.5 rounded-full align-middle"></span>
							<span id="{uid}-changed" class="sr-only">{labels.changedFromTheDefault()}</span>
						{/if}
					</label>
					{#if envOverride}
						<EnvOverrideLock />
					{/if}
				</div>
				{#if description}
					<p id="{uid}-desc" class="text-caption text-fg-muted max-w-[68ch]">
						{#if typeof description === 'string'}{description}{:else}{@render description()}{/if}
					</p>
				{/if}
				{#if disabledReason}
					<span id="{uid}-reason" class="sr-only">{disabledReason}</span>
				{/if}
			</div>
			<!-- Outside the control's box, so a control that wraps under the text leaves the reset on the title line -->
			{#if changed && onReset && !envOverride}
				<Tooltip.Root>
					<Tooltip.Trigger>
						{#snippet child({ props })}
							<Button
								{...props}
								variant="ghost"
								size="icon-xs"
								class="sm:-me-3"
								aria-label={labels.resetSettingToDefault({ setting: title })}
								onclick={reset}
							>
								<RotateCcwIcon />
							</Button>
						{/snippet}
					</Tooltip.Trigger>
					<Tooltip.Content>{labels.resetToDefault()}</Tooltip.Content>
				</Tooltip.Root>
			{/if}
			<fieldset class="contents" disabled={envOverride}>
				<div
					bind:this={controlContainer}
					class={cn(
						'flex items-center gap-2',
						stacked
							? 'basis-full'
							: 'shrink-0 justify-end max-sm:not-has-[>[data-slot=switch]:only-child]:basis-full max-sm:not-has-[>[data-slot=switch]:only-child]:justify-start'
					)}
				>
					{@render control({ id: controlId, 'aria-describedby': describedBy })}
				</div>
			</fieldset>
		</div>
		<!-- The spacing above sits inside the animated element, so it opens and closes with the block -->
		{#if nested}
			<div transition:reveal>
				<div class="pt-3">
					<div class="bg-surface-sunken rounded-lg px-4">{@render nested()}</div>
				</div>
			</div>
		{/if}
		<!-- The note closes the row below any nested settings, so it never splits a setting from its description -->
		{#if consequence}
			<div transition:reveal>
				<p
					id="{uid}-consequence"
					class="text-caption text-fg-muted border-border mt-3 flex items-start gap-1.5 border-t border-dashed pt-2.5"
				>
					{#if risk}
						<WarningIcon class="text-warning-solid mt-0.5 size-3.5 shrink-0" />
					{:else}
						<HintIcon class="mt-0.5 size-3.5 shrink-0" />
					{/if}
					{consequence}
				</p>
			</div>
		{/if}
	</div>
</div>
