<script lang="ts">
	import { clickGuard } from '#lib/utils/click-guard.js';
	import { cn } from '#lib/utils/style.js';
	import { modKey } from '#lib/utils/keyboard.js';
	import { Button } from '#lib/components/button/index.js';
	import * as Tooltip from '#lib/components/tooltip/index.js';
	import { getUiLabels } from '#lib/labels.js';
	import CircleAlertIcon from '~icons/solar/danger-circle-bold-duotone';
	import CircleCheckIcon from '~icons/solar/check-circle-bold-duotone';
	import { tick } from 'svelte';
	import { cubicOut } from 'svelte/easing';
	import { reducedMotion } from '#lib/components/appearance/index.js';

	const labels = getUiLabels();

	let {
		count,
		saving = false,
		status = null,
		onsave,
		ondiscard
	}: {
		// How many changes are unsaved, the bar hides at zero unless it has a status to show
		count: number;
		saving?: boolean;
		status?: { type: 'success' | 'error'; message: string } | null;
		// Returns or resolves to 'invalid' when a field failed validation, which brings the first one into view
		onsave: () => unknown;
		ondiscard: () => void;
	} = $props();

	const ROW_HEIGHT = 52;
	const VIEWPORT_MARGIN = 16;
	const INSET = 16;
	const INSET_BUTTONS = 8;

	const MOTION = 'duration-[380ms] ease-[cubic-bezier(0.22,1,0.36,1)]';
	const LAYER = 'absolute top-0 flex items-center whitespace-nowrap';
	const SLOT_GLYPH = 'col-start-1 row-start-1 size-3.5 transition-opacity duration-(--dur-fast)';

	type BloomTint = 'pending' | 'success' | 'error';

	let shake = $state(false);
	let blocked = $state(false);
	let bloom = $state<{ tint: BloomTint }>();
	let barWidth = $state<number>();
	let compact = $state(false);
	let column = $state<{ left: number; width: number }>();
	let frame = $state<HTMLElement>();
	let pendingMessage = $state<HTMLElement>();
	let statusMessage = $state<HTMLElement>();
	let actions = $state<HTMLElement>();

	const animate = $derived(!reducedMotion.current);
	const showingStatus = $derived(!!status);
	const showingActions = $derived(count > 0);
	const barOpen = $derived(showingActions || showingStatus);
	const pendingText = $derived(labels.countUnsavedChanges({ count }));
	const announcement = $derived(
		status?.message ??
			(blocked ? labels.saveOrDiscardBeforeLeaving() : showingActions ? pendingText : '')
	);

	// The status line keeps its last message while it slides away, so the bar does not shrink under it
	let shownStatus = $state<typeof status>(null);
	$effect(() => {
		if (status) shownStatus = status;
	});

	// Settled means in view; the other line waits a row height away
	const pendingSettled = $derived(!showingStatus && !compact);
	const statusSettled = $derived(showingStatus && !compact);

	// A new object every time, so {#key} remounts the layer and replays the animation
	function flashBloom(tint: BloomTint) {
		bloom = { tint };
	}

	$effect(() => {
		if (barOpen) flashBloom('pending');
	});

	$effect(() => {
		if (status) flashBloom(status.type === 'error' ? 'error' : 'success');
	});

	// The bar is mounted outside the shell, so it follows the page's <main> to center on the content column rather than the window
	function measureColumn() {
		const rect = document.querySelector('main')?.getBoundingClientRect();
		column = rect && { left: rect.left, width: rect.width };
	}

	function measure() {
		const message = showingStatus ? statusMessage : pendingMessage;
		if (!message || !actions || !frame) return;

		// The line carries its own trailing inset; offsetWidth ignores the scale the buttons carry while fading, and rounding the text up keeps its last glyph
		const end = showingActions ? actions.offsetWidth + INSET_BUTTONS : 0;
		const roomy = INSET + Math.ceil(message.getBoundingClientRect().width) + end;

		// An unmeasured frame reports no width, which must not read as "nothing fits"
		const available = frame.clientWidth ? frame.clientWidth - 2 * VIEWPORT_MARGIN : Infinity;

		compact = showingActions && roomy > available;
		barWidth = Math.min(compact ? actions.offsetWidth + 2 * INSET_BUTTONS : roomy, available);
	}

	$effect(measure);

	// Catches what no state change announces: a longer message, a font loading, the viewport resizing, the sidebar collapsing
	$effect(() => {
		if (!barOpen) return;
		const main = document.querySelector('main');
		const layers = [pendingMessage, statusMessage, actions, main, main?.parentElement].filter(
			(layer) => !!layer
		);

		const observer = new ResizeObserver(() => {
			measureColumn();
			measure();
		});
		for (const layer of layers) observer.observe(layer);

		return () => observer.disconnect();
	});

	function rise(_node: HTMLElement, { duration = 220 } = {}) {
		return {
			duration: animate ? duration : 0,
			easing: cubicOut,
			css: (t: number, u: number) =>
				`opacity: ${t}; transform: translateY(${u * 8}px) scale(${0.98 + t * 0.02})`
		};
	}

	// Call when a navigation was blocked because it would lose the changes
	export function warn() {
		shake = true;
		blocked = true;
		flashBloom('pending');
	}

	$effect(() => {
		if (!showingActions) blocked = false;
	});

	function handleSaveShortcut(event: KeyboardEvent) {
		if (event.key.toLowerCase() !== 's' || !(event.metaKey || event.ctrlKey)) return;
		if (!showingActions || saving) return;

		event.preventDefault();
		void save();
	}

	async function save() {
		if ((await onsave()) === 'invalid') await revealFirstInvalidField();
	}

	// Brings the first field that failed validation into view, switching to the tab that contains
	// it if necessary, since the bar is global while the field may sit on a hidden tab.
	async function revealFirstInvalidField() {
		await tick();
		const field = document.querySelector<HTMLElement>(
			'[aria-invalid="true"], [data-slot="field-error"]'
		);
		if (!field) return;

		for (
			let panel = field.closest<HTMLElement>('[role="tabpanel"]');
			panel;
			panel = panel.parentElement?.closest<HTMLElement>('[role="tabpanel"]') ?? null
		) {
			const value = panel.dataset.value;
			if (value === undefined) continue;
			panel
				.closest('[data-slot="tabs"]')
				?.querySelector<HTMLElement>(`[role="tab"][data-value="${CSS.escape(value)}"]`)
				?.click();
		}

		await tick();
		field.scrollIntoView({ block: 'center', behavior: animate ? 'smooth' : 'instant' });
		field.focus({ preventScroll: true });
	}
</script>

<svelte:window onkeydown={handleSaveShortcut} />

<p class="sr-only" aria-live="polite">{announcement}</p>

{#if barOpen}
	<div
		bind:this={frame}
		class={cn(
			'fixed bottom-[calc(--spacing(5)+env(safe-area-inset-bottom))] z-(--z-bar) flex',
			compact ? 'justify-end' : 'justify-center',
			shake && 'animate-shake'
		)}
		style:left="{column?.left ?? 0}px"
		style:width={column ? `${column.width}px` : '100%'}
		style:padding-inline="{VIEWPORT_MARGIN}px"
		transition:rise
		onanimationend={() => (shake = false)}
	>
		<div
			role="region"
			aria-label={labels.unsavedChanges()}
			class={cn(
				'bg-inverse text-inverse-fg shadow-overlay inset-ring-inverse-border relative isolate max-w-full overflow-hidden rounded-lg inset-ring',
				animate && `transition-[width] ${MOTION}`
			)}
			style:height="{ROW_HEIGHT}px"
			style:width={barWidth ? `${barWidth}px` : undefined}
		>
			{#if animate && bloom}
				{#key bloom}
					<span
						aria-hidden="true"
						class="animate-bloom pointer-events-none absolute inset-0 -z-1 bloom-{bloom.tint}"
					></span>
				{/key}
			{/if}

			<span
				bind:this={pendingMessage}
				class={cn(LAYER, 'gap-2.5 pe-4', animate && `transition-[translate] ${MOTION}`)}
				style:height="{ROW_HEIGHT}px"
				style:inset-inline-start="{INSET}px"
				style:translate={pendingSettled ? '0' : `0 -${ROW_HEIGHT}px`}
				inert={!pendingSettled}
			>
				<span aria-hidden="true" class="grid size-3.5 place-items-center">
					<span class="bg-warning-solid size-2 rounded-full"></span>
				</span>
				<span class="text-control font-medium tabular-nums">{pendingText}</span>
			</span>

			<span
				bind:this={statusMessage}
				class={cn(LAYER, 'gap-2.5 pe-4', animate && `transition-[translate] ${MOTION}`)}
				style:height="{ROW_HEIGHT}px"
				style:inset-inline-start="{INSET}px"
				style:translate={statusSettled ? '0' : `0 ${ROW_HEIGHT}px`}
				inert={!statusSettled}
			>
				<span aria-hidden="true" class="grid">
					<CircleCheckIcon
						class={cn(
							SLOT_GLYPH,
							'text-success-solid',
							shownStatus?.type !== 'success' && 'opacity-0'
						)}
					/>
					<CircleAlertIcon
						class={cn(
							SLOT_GLYPH,
							'text-danger-solid',
							shownStatus?.type !== 'error' && 'opacity-0'
						)}
					/>
				</span>
				<span class="text-control font-medium">{shownStatus?.message ?? ''}</span>
			</span>

			<span
				bind:this={actions}
				class={cn(
					LAYER,
					'gap-1',
					animate && `transition-[opacity,scale] ${MOTION}`,
					!showingActions && 'scale-[0.96] opacity-0'
				)}
				style:height="{ROW_HEIGHT}px"
				style:inset-inline-end="{INSET_BUTTONS}px"
				inert={!showingActions}
			>
				<Button
					variant="ghost"
					size="sm"
					class="text-inverse-fg before:bg-inverse-hover focus-visible:outline-inverse-fg"
					disabled={saving}
					onclick={ondiscard}
				>
					{labels.discard()}
				</Button>
				<!-- The bar lives outside the settings shell's tooltip provider -->
				<Tooltip.Provider>
					<Tooltip.Root>
						<Tooltip.Trigger>
							{#snippet child({ props })}
								<Button
									{...props}
									{@attach clickGuard}
									variant="inverse"
									size="sm"
									isLoading={saving}
									onclick={save}
								>
									{labels.save()}
								</Button>
							{/snippet}
						</Tooltip.Trigger>
						<Tooltip.Content>
							{labels.save()}
							<kbd class="text-inverse-muted font-sans">{modKey}S</kbd>
						</Tooltip.Content>
					</Tooltip.Root>
				</Tooltip.Provider>
			</span>
		</div>
	</div>
{/if}

<style>
	@keyframes shake {
		0%,
		100% {
			transform: translateX(0);
		}

		25% {
			transform: translateX(-10px);
		}

		50% {
			transform: translateX(10px);
		}

		75% {
			transform: translateX(-10px);
		}
	}

	.animate-shake {
		animation: shake 0.5s ease-in-out;
	}

	/* Marks a moment: the bar arriving, a save settling, a blocked navigation */
	@keyframes bloom {
		0% {
			opacity: 0;
		}

		30% {
			opacity: 1;
		}

		100% {
			opacity: 0;
		}
	}

	.animate-bloom {
		animation: bloom 1.5s ease-out forwards;
	}

	/* The bar's inverse surface is dark in both themes, so one glow rising from under it reads as light in light and dark mode */
	.bloom-pending,
	.bloom-success,
	.bloom-error {
		background: radial-gradient(
			130% 150% at 50% 130%,
			color-mix(in srgb, var(--bloom-tint) 30%, transparent),
			transparent 70%
		);
	}

	.bloom-pending {
		--bloom-tint: var(--warning-solid);
	}

	/* Waits out the bar's 380ms motion so it blooms after the width settles, and `both` keeps it hidden during that wait */
	.bloom-success {
		--bloom-tint: var(--success-solid);
		animation-delay: 380ms;
		animation-fill-mode: both;
	}

	.bloom-error {
		--bloom-tint: var(--danger-solid);
	}
</style>
