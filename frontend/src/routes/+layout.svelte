<script lang="ts">
	import { beforeNavigate } from '$app/navigation';
	import { applyAppearance } from '#lib/components/appearance/appearance.svelte.ts';
	import ConfirmDialog from '#lib/components/confirm-dialog/confirm-dialog.svelte';
	import Error from '#lib/components/error.svelte';
	import NavigationProgress from '#lib/components/navigation-progress.svelte';
	import SignInAgainDialog from '#lib/components/sign-in-again-dialog.svelte';
	import SudoDialog from '#lib/components/sudo-dialog.svelte';
	import { setUiLabels } from '@pocket-id/ui/labels';
	import { Toaster } from '@pocket-id/ui/sonner';
	import UnsavedChangesBar from '#lib/components/unsaved-changes-bar.svelte';
	import unsavedChanges from '#lib/stores/unsaved-changes-store.svelte.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { startPageTrace } from '#lib/utils/tracing-util.ts';
	import { mode, ModeWatcher } from 'mode-watcher';
	import { type Snippet } from 'svelte';
	import '../app.css';
	import type { LayoutData } from './$types';

	// Start a new page-level trace on each navigation so a page view and the API calls it triggers are correlated as a single trace.
	beforeNavigate((nav) => {
		if (!nav.shallow) startPageTrace(nav.to?.route.id);
	});

	let {
		data,
		children
	}: {
		data: LayoutData;
		children: Snippet;
	} = $props();

	const { appConfig } = data;

	setUiLabels({ close: m.close, optional: m.field_optional });
	applyAppearance();

	// While the unsaved bar shows, toasts rise above it (its height plus 8px)
	const barOpen = $derived(unsavedChanges.hasChanges || !!unsavedChanges.status);
</script>

<!-- Without a secure context the browser drops the Secure session cookie and hides WebAuthn, so signing up or in would only fail later in confusing ways -->
{#if !window.isSecureContext}
	<Error message={m.insecure_context_error()} showButton={false} />
{:else if !appConfig}
	<Error message={m.critical_error_occurred_contact_administrator()} showButton={false} />
{:else}
	{@render children()}
{/if}
<Toaster
	theme={mode.current}
	offset={barOpen ? { bottom: 80 } : undefined}
	mobileOffset={{
		bottom: `calc(${barOpen ? 80 : 16}px + env(safe-area-inset-bottom))`
	}}
/>
<NavigationProgress />
<ConfirmDialog />
<SignInAgainDialog />
<SudoDialog />
<UnsavedChangesBar />
<ModeWatcher disableTransitions={false} />
