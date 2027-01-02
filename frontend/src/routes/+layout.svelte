<script lang="ts">
	import { beforeNavigate } from '$app/navigation';
	import { navigating } from '$app/state';
	import { applySavedAndDraft } from '#lib/components/appearance/appearance.svelte.ts';
	import { ConfirmDialog } from '@pocket-id/ui/confirm-dialog';
	import Error from '#lib/components/error.svelte';
	import { NavigationProgress } from '@pocket-id/ui/navigation-progress';
	import SignInAgainDialog from '#lib/components/sign-in-again-dialog.svelte';
	import SudoDialog from '#lib/components/sudo-dialog.svelte';
	import { setUiLabels, type UiLabels } from '@pocket-id/ui/labels';
	import { Toaster } from '@pocket-id/ui/sonner';
	import UnsavedChangesBar from '#lib/components/unsaved-changes-bar.svelte';
	import unsavedChanges from '#lib/stores/unsaved-changes-store.svelte.ts';
	import { appReveal } from '#lib/stores/app-reveal-store.svelte.ts';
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

	// The type check makes sure no label of the package is left in English
	setUiLabels({
		accountMenu: m.account_menu,
		add: m.add,
		addAnother: m.add_another,
		advanced: m.advanced,
		breadcrumb: m.breadcrumb,
		cancel: m.cancel,
		changedFromTheDefault: m.changed_from_the_default,
		close: m.close,
		collapseSidebar: m.collapse_sidebar,
		configSetByEnv: m.config_set_by_env,
		confirm: m.confirm,
		copied: m.copied,
		copy: m.copy,
		countChanged: m.count_changed,
		countUnsavedChanges: m.count_unsaved_changes,
		days: m.days,
		discard: m.discard,
		dismiss: m.dismiss,
		docs: m.docs,
		durationUnitFor: m.duration_unit_for,
		expandSidebar: m.expand_sidebar,
		hide: m.hide,
		hours: m.hours,
		logo: m.logo,
		main: m.main,
		menu: m.menu,
		minutes: m.minutes,
		nameLogo: m.name_logo,
		next: m.next,
		noItemsFound: m.no_items_found,
		optional: m.field_optional,
		pageSize: m.page_size,
		pagination: m.pagination,
		paginationRange: m.pagination_range,
		perPage: m.per_page,
		previous: m.previous,
		removeUrl: m.remove_url,
		resetSettingToDefault: m.reset_setting_to_default,
		resetToDefault: m.reset_to_default,
		resizeSidebar: m.resize_sidebar,
		save: m.save,
		saveOrDiscardBeforeLeaving: m.save_or_discard_before_leaving,
		search: m.search,
		searchOrJumpTo: m.search_or_jump_to,
		selectADate: m.select_a_date,
		selectAnOption: m.select_an_option,
		show: m.show,
		signOut: m.sign_out,
		thingsNeedYourAttention: m.things_need_your_attention,
		unsavedChanges: m.unsaved_changes,
		updateAvailable: m.update_available
	} satisfies UiLabels);
	applySavedAndDraft();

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
<!-- The app has already loaded when the sign-up card starts unfolding, so the bar finishes then instead of running over the unfold -->
<NavigationProgress active={!!navigating.to && !navigating.shallow && !appReveal.pending} />
<ConfirmDialog />
<SignInAgainDialog />
<SudoDialog />
<UnsavedChangesBar />
<ModeWatcher disableTransitions={false} />
