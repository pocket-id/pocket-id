<script lang="ts">
	import type { Snippet } from 'svelte';

	let { children }: { children: Snippet } = $props();
</script>

<!-- On phones the decision sticks to the bottom of a sheet taller than the window, reaching the sheet's edges through the padding variables login-wrapper sets on its column -->
<!-- The login widget keeps every step in one narrow column, so its decision sticks to the bottom of the desktop card as well -->
<!-- Its hairline shows only while the column reports content below the fold, and data-action-panel gives the column the scroll padding that keeps keyboard focus from hiding under it -->
<div
	class="max-sm:bg-surface max-sm:group-data-content-below/sheet:border-border sm:in-data-login-widget:bg-surface sm:in-data-login-widget:group-data-content-below/sheet:border-border max-sm:sticky max-sm:-bottom-(--sheet-b) max-sm:-mx-(--sheet-x) max-sm:-mt-3 max-sm:-mb-(--sheet-b) max-sm:border-t max-sm:border-transparent max-sm:px-(--sheet-x) max-sm:pt-3 max-sm:pb-(--sheet-b) max-sm:transition-colors max-sm:duration-(--dur-fast) sm:in-data-login-widget:sticky sm:in-data-login-widget:bottom-0 sm:in-data-login-widget:-mx-10 sm:in-data-login-widget:-mt-3 sm:in-data-login-widget:-mb-10 sm:in-data-login-widget:border-t sm:in-data-login-widget:border-transparent sm:in-data-login-widget:px-10 sm:in-data-login-widget:pt-3 sm:in-data-login-widget:pb-7"
	data-action-panel
>
	{@render children()}
</div>
