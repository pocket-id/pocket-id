<script lang="ts">
	import { PersistedState } from 'runed';
	import AppSidebar from './app-sidebar.svelte';
	import PhoneNav from './phone-nav.svelte';
	import type { ShellProps } from './types.js';

	let { children, ...nav }: ShellProps = $props();

	const collapsed = new PersistedState('sidebar-collapsed', false);
</script>

<div class="bg-surface flex min-h-dvh">
	<AppSidebar {...nav} bind:collapsed={collapsed.current} />
	<div class="flex min-w-0 flex-1 flex-col">
		<PhoneNav {...nav} />
		{@render children()}
	</div>
</div>
