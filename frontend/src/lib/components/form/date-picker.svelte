<script lang="ts">
	import { getLocale } from '#lib/paraglide/runtime.js';
	import { getLocalTimeZone, today } from '@internationalized/date';
	import { DatePicker } from '@pocket-id/ui/date-picker';
	import type { ComponentProps } from 'svelte';

	let {
		value = $bindable(),
		...restProps
	}: Omit<ComponentProps<typeof DatePicker>, 'locale' | 'minValue'> = $props();
</script>

<!-- Every picked date is an expiry that takes effect at the start of that day, so today is already too late -->
<DatePicker
	bind:value
	locale={getLocale()}
	minValue={today(getLocalTimeZone()).add({ days: 1 })}
	{...restProps}
/>
