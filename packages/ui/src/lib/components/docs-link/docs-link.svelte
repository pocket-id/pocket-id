<script lang="ts">
	import { getUiLabels } from '#lib/labels.js';
	import ArrowUpRightIcon from '~icons/solar/arrow-right-up-linear';

	const labels = getUiLabels();

	let { href }: { href: string } = $props();
</script>

<a {href} target="_blank" rel="noreferrer" class="inline-link inline-flex items-center gap-1">
	{labels.docs()}
	<ArrowUpRightIcon class="size-3 rtl:-scale-x-100" />
</a>
