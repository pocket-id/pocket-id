<script lang="ts">
	import { beforeNavigate } from '$app/navigation';
	import unsavedChanges from '#lib/stores/unsaved-changes-store.svelte.ts';
	import { UnsavedChangesBar } from '@pocket-id/ui/unsaved-changes-bar';

	let bar: UnsavedChangesBar;

	beforeNavigate((nav) => {
		if (nav.shallow || !unsavedChanges.hasChanges) return;

		// Cancelling a full page unload makes the browser show its own "leave site?" prompt.
		nav.cancel();
		if (nav.type !== 'leave') bar.warn();
	});

	// A fresh edit supersedes any status message left over from a previous save.
	$effect(() => {
		if (unsavedChanges.hasChanges) unsavedChanges.clearStatus();
	});
</script>

<UnsavedChangesBar
	bind:this={bar}
	count={unsavedChanges.dirtyCount}
	saving={unsavedChanges.saving}
	status={unsavedChanges.status}
	onsave={unsavedChanges.saveAll}
	ondiscard={unsavedChanges.discardAll}
/>
