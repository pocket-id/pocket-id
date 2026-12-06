<script lang="ts">
	import SettingRow from '#lib/components/setting-row.svelte';
	import { Button } from '@pocket-id/ui/button';
	import { m } from '#lib/paraglide/messages.js';
	import ChevronRightIcon from '~icons/solar/alt-arrow-right-linear';
	import KeyIcon from '~icons/solar/key-bold-duotone';

	let { count }: { count: Promise<number> } = $props();
</script>

<SettingRow title={m.api_keys()} icon={KeyIcon}>
	{#snippet description()}
		{#await count then count}
			{count === 0 ? m.no_api_keys() : m.api_keys_count({ count })}
		{/await}
	{/snippet}
	{#snippet control()}
		<!-- The chevron glyph carries empty space beside it, so a tighter end padding looks even with the start -->
		<Button variant="secondary" size="sm" class="pe-2" href="/settings/account/api-keys">
			{m.manage()}
			<ChevronRightIcon class="rtl:-scale-x-100" />
		</Button>
	{/snippet}
</SettingRow>
