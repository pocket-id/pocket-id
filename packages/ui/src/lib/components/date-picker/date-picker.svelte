<script lang="ts">
	import { Calendar } from '#lib/components/calendar/index.js';
	import { filledFieldClass } from '#lib/components/input/index.js';
	import * as Popover from '#lib/components/popover/index.js';
	import { getUiLabels } from '#lib/labels.js';
	import { cn } from '#lib/utils/style.js';
	import {
		CalendarDate,
		DateFormatter,
		getLocalTimeZone,
		type DateValue
	} from '@internationalized/date';
	import CalendarIcon from '~icons/solar/calendar-linear';
	import type { HTMLAttributes } from 'svelte/elements';

	type Props = {
		value?: Date;
		id?: string;
		locale: string;
		minValue?: DateValue;
	} & HTMLAttributes<HTMLDivElement>;

	const labels = getUiLabels();

	let { value = $bindable(undefined), id, locale, minValue, ...restProps }: Props = $props();

	let calendarDisplayDate: CalendarDate | undefined = $state(
		value ? dateToCalendarDate(value) : undefined
	);

	let open = $state(false);

	function dateToCalendarDate(d: Date): CalendarDate {
		return new CalendarDate(d.getFullYear(), d.getMonth() + 1, d.getDate());
	}

	$effect(() => {
		if (value) {
			const newInternalCalendarDate = dateToCalendarDate(value);
			if (!calendarDisplayDate || calendarDisplayDate.compare(newInternalCalendarDate) !== 0) {
				calendarDisplayDate = newInternalCalendarDate;
			}
		} else {
			if (calendarDisplayDate !== undefined) {
				calendarDisplayDate = undefined;
			}
		}
	});

	function handleCalendarInteraction(newDateValue?: DateValue) {
		open = false;
		calendarDisplayDate = newDateValue as CalendarDate | undefined;
		if (calendarDisplayDate) {
			const newExternalDate = calendarDisplayDate.toDate(getLocalTimeZone());
			if (!value || value.getTime() !== newExternalDate.getTime()) {
				value = newExternalDate;
			}
		} else {
			if (value !== undefined) {
				value = undefined;
			}
		}
	}

	const df = $derived(new DateFormatter(locale, { dateStyle: 'long' }));
</script>

<div class="w-full" {...restProps}>
	<Popover.Root bind:open>
		<Popover.Trigger {id} class="w-full">
			{#snippet child({ props })}
				<button
					{...props}
					class={cn(
						filledFieldClass,
						'text-body flex h-(--h-md) w-full items-center gap-2 rounded-sm px-3.5 max-sm:text-[16px]',
						!value && 'text-fg-muted'
					)}
					aria-label={labels.selectADate()}
				>
					<CalendarIcon class="text-fg-muted size-4 shrink-0" />
					{calendarDisplayDate
						? df.format(calendarDisplayDate.toDate(getLocalTimeZone()))
						: labels.selectADate()}
				</button>
			{/snippet}
		</Popover.Trigger>
		<Popover.Content class="w-auto p-0" align="start">
			<Calendar
				type="single"
				bind:value={() => calendarDisplayDate, (newValue) => handleCalendarInteraction(newValue)}
				{minValue}
				{locale}
				initialFocus
			/>
		</Popover.Content>
	</Popover.Root>
</div>
