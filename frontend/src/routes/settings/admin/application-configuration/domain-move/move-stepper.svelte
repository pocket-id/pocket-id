<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import { cn } from '@pocket-id/ui/utils';
	import CheckIcon from '~icons/solar/check-linear';
	import WarningIcon from '~icons/solar/danger-triangle-bold-duotone';

	let {
		steps,
		selected,
		locked,
		onSelect
	}: {
		steps: { label: string; state: 'todo' | 'done' | 'attention' }[];
		selected: number;
		// Keeps the admin on the selected step, while the others have nothing to show
		locked: boolean;
		onSelect: (step: number) => void;
	} = $props();

	const filled = $derived(steps.map((step, index) => step.state !== 'todo' || index === selected));

	// The segments read as one bar, so those that change at once fill or empty one after the other in the direction the admin moves
	// What was shown before lives outside of the reactive state, because it only says how to get from there to here
	let shown: boolean[] = [];
	let shownSelected = 0;
	let fromStart: boolean[] = [];
	const motion = $derived.by(() => {
		const forward = selected >= shownSelected;
		const changed = filled.flatMap((fill, index) => (fill !== !!shown[index] ? [index] : []));
		if (!forward) changed.reverse();

		// A lone segment takes its time, while a chain moves at one speed and only slows down at its end
		const duration = changed.length > 1 ? 'var(--dur-base)' : 'var(--dur-slow)';
		const styles = filled.map((_, index) => {
			const turn = changed.indexOf(index);
			if (turn < 0) return undefined;
			const easing = turn === changed.length - 1 ? 'var(--ease-out)' : 'linear';
			// The color is in place at once, so a segment never changes it while it grows
			return `transition-duration: ${duration}, 0s; transition-delay: calc(${duration} * ${turn}), 0s; transition-timing-function: ${easing}, linear`;
		});

		// A segment fills from the side the bar comes from and empties towards the side it leaves to
		fromStart = filled.map((fill, index) =>
			changed.includes(index) ? fill === forward : (fromStart[index] ?? true)
		);
		shown = filled;
		shownSelected = selected;
		return { styles, fromStart };
	});

	const markClass =
		'col-start-1 row-start-1 size-3.5 transition-[opacity,scale] duration-(--dur-base) ease-out';
</script>

<nav aria-label={m.domain_move_steps()}>
	<ol class="grid grid-cols-4 gap-2">
		{#each steps as step, index (step.label)}
			<li>
				<button
					type="button"
					disabled={locked}
					aria-current={index === selected ? 'step' : undefined}
					class="group/step focus-visible:outline-ring flex w-full flex-col gap-2.5 rounded-xs text-start focus-visible:outline-2 focus-visible:outline-offset-4"
					onclick={() => onSelect(index)}
				>
					<!-- The segment fills when the step is opened or done, also when the page loads -->
					<span class="bg-border block h-1 w-full overflow-hidden rounded-full">
						<span
							style={motion.styles[index]}
							class={cn(
								'block h-full rounded-full transition-[scale,background-color] duration-(--dur-slow) ease-(--ease-out) starting:[scale:0_1]',
								motion.fromStart[index]
									? 'origin-left rtl:origin-right'
									: 'origin-right rtl:origin-left',
								filled[index] ? '[scale:1_1]' : '[scale:0_1]',
								step.state === 'done' && 'bg-success-solid',
								step.state === 'attention' && 'bg-warning-solid',
								step.state === 'todo' && 'bg-fg'
							)}
						></span>
					</span>
					<span
						class={cn(
							'text-control max-sm:text-caption flex items-center gap-1.5 transition-colors duration-(--dur-fast)',
							index === selected
								? 'text-fg font-semibold'
								: 'text-fg-muted group-enabled/step:group-hover/step:text-fg'
						)}
					>
						<span class="truncate">{step.label}</span>
						<span class="grid shrink-0" aria-hidden="true">
							<CheckIcon
								class={cn(
									markClass,
									'text-success-solid',
									step.state !== 'done' && 'scale-60 opacity-0'
								)}
							/>
							<WarningIcon
								class={cn(
									markClass,
									'text-warning-solid',
									step.state !== 'attention' && 'scale-60 opacity-0'
								)}
							/>
						</span>
						{#if step.state !== 'todo'}
							<span class="sr-only">
								{step.state === 'done' ? m.done() : m.domain_move_needs_attention()}
							</span>
						{/if}
					</span>
				</button>
			</li>
		{/each}
	</ol>
</nav>
