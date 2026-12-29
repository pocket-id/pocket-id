<script lang="ts">
	import { previewMode } from '#lib/components/appearance/appearance.svelte.ts';
	import { m } from '#lib/paraglide/messages.js';
	import MoonIcon from '~icons/solar/moon-linear';
	import SunIcon from '~icons/solar/sun-2-linear';
	import IconSwitch from './icon-switch.svelte';

	let { class: className }: { class?: string } = $props();

	const modes = [
		{ value: 'light', label: m.light(), icon: SunIcon },
		{ value: 'dark', label: m.dark(), icon: MoonIcon }
	] as const;
</script>

<IconSwitch
	label={m.appearance_preview_mode()}
	options={modes}
	class={className}
	bind:value={previewMode.current}
/>
