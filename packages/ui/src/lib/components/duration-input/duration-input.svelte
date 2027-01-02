<script lang="ts">
	import * as ButtonGroup from '#lib/components/button-group/index.js';
	import * as Field from '#lib/components/field/index.js';
	import { Input } from '#lib/components/input/index.js';
	import * as Select from '#lib/components/select/index.js';
	import { EnvOverrideLock } from '#lib/components/env-override-lock/index.js';
	import { getUiLabels } from '#lib/labels.js';
	import { untrack } from 'svelte';

	type DurationUnit = 'minutes' | 'hours' | 'days';

	const minutesPerUnit: Record<DurationUnit, number> = {
		minutes: 1,
		hours: 60,
		days: 24 * 60
	};
	const minimumMinutes = 1;
	const maximumMinutes = 365 * 24 * 60;

	const labels = getUiLabels();

	let {
		id,
		label,
		description,
		input = $bindable(),
		changed = false,
		envOverride = false
	}: {
		id: string;
		label: string;
		description?: string;
		input: { value: number; error: string | null };
		changed?: boolean;
		// Makes the input read-only and marks it as set by an environment variable
		envOverride?: boolean;
	} = $props();

	function preferredUnit(minutes: number): DurationUnit {
		if (minutes % minutesPerUnit.days === 0) return 'days';
		if (minutes % minutesPerUnit.hours === 0) return 'hours';
		return 'minutes';
	}

	function formatAmount(value: number): string {
		return Number(value.toFixed(10)).toString();
	}

	let unit = $state<DurationUnit>(preferredUnit(input.value));
	let amount = $state(untrack(() => formatAmount(input.value / minutesPerUnit[unit])));
	// The minutes that `amount` and `unit` currently represent. Only a value that arrives from
	// outside (e.g. after discarding changes) re-derives them, so that switching the unit isn't
	// undone by the rounding of the displayed amount.
	let displayedMinutes = input.value;

	$effect(() => {
		const minutes = input.value;
		if (Object.is(minutes, displayedMinutes)) return;

		displayedMinutes = minutes;
		if (!Number.isFinite(minutes)) return;
		unit = preferredUnit(minutes);
		amount = formatAmount(minutes / minutesPerUnit[unit]);
	});

	function updateAmount(event: Event) {
		amount = (event.currentTarget as HTMLInputElement).value;
		displayedMinutes = amount === '' ? Number.NaN : Number(amount) * minutesPerUnit[unit];
		input.value = displayedMinutes;
		input.error = null;
	}

	function updateUnit(value: string | undefined) {
		if (!value) return;

		unit = value as DurationUnit;
		if (Number.isFinite(input.value)) {
			amount = formatAmount(input.value / minutesPerUnit[unit]);
		}
	}

	function unitLabel(value: DurationUnit): string {
		switch (value) {
			case 'minutes':
				return labels.minutes();
			case 'hours':
				return labels.hours();
			case 'days':
				return labels.days();
		}
	}
</script>

<Field.Field>
	<div class="flex items-center gap-2">
		<Field.Label for={id}>{label}</Field.Label>
		{#if changed}
			<span class="bg-fg size-1.5 shrink-0 rounded-full"></span>
			<span class="sr-only">{labels.changedFromTheDefault()}</span>
		{/if}
		{#if envOverride}
			<EnvOverrideLock />
		{/if}
	</div>
	<fieldset class="flex min-w-0 flex-col gap-1.5" disabled={envOverride}>
		<ButtonGroup.Root class="w-full">
			<Input
				{id}
				type="number"
				value={amount}
				min={minimumMinutes / minutesPerUnit[unit]}
				max={maximumMinutes / minutesPerUnit[unit]}
				step={minimumMinutes / minutesPerUnit[unit]}
				aria-invalid={!!input.error}
				oninput={updateAmount}
			/>
			<Select.Root type="single" value={unit} onValueChange={updateUnit}>
				<Select.Trigger
					class="w-32"
					aria-label={labels.durationUnitFor({ name: label })}
					aria-invalid={!!input.error}
				>
					{unitLabel(unit)}
				</Select.Trigger>
				<Select.Content>
					<Select.Group>
						{#each ['minutes', 'hours', 'days'] as option (option)}
							<Select.Item value={option}>{unitLabel(option as DurationUnit)}</Select.Item>
						{/each}
					</Select.Group>
				</Select.Content>
			</Select.Root>
		</ButtonGroup.Root>
		{#if input.error}
			<Field.Error>{input.error}</Field.Error>
		{:else if description}
			<Field.Description>{description}</Field.Description>
		{/if}
	</fieldset>
</Field.Field>
