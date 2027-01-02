<script lang="ts">
	import { cachedClientLogo } from '#lib/utils/cached-asset-util.ts';
	import { TileAvatar } from '@pocket-id/ui/tile-avatar';
	import { mode } from 'mode-watcher';
	import type { ComponentProps } from 'svelte';

	let {
		id,
		name,
		hasLogo,
		size
	}: {
		id: string;
		name: string;
		hasLogo: boolean;
		size?: ComponentProps<typeof TileAvatar>['size'];
	} = $props();
</script>

<TileAvatar
	{name}
	{size}
	src={hasLogo ? cachedClientLogo.getUrl(id, mode.current === 'light') : undefined}
/>
