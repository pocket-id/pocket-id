<script lang="ts">
	import { onNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import AttentionBanner, { type BannerItem } from '#lib/components/attention-banner.svelte';
	import CommandPalette from '#lib/components/shell/command-palette.svelte';
	import { navGroups } from '#lib/components/shell/nav-items.ts';
	import { appearance, reducedMotion } from '#lib/components/appearance/appearance.svelte.ts';
	import { shells } from '#lib/components/shell/variants/registry.ts';
	import * as Tooltip from '@pocket-id/ui/tooltip';
	import { m } from '#lib/paraglide/messages.js';
	import { appReveal } from '#lib/stores/app-reveal-store.svelte.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import { pageTransition } from '#lib/stores/page-transition-store.svelte.ts';
	import userStore from '#lib/stores/user-store.ts';
	import { isEmailVerificationPending } from '#lib/utils/email-verification-util.ts';
	import { cn } from '@pocket-id/ui/utils';
	import type { Snippet } from 'svelte';
	import type { LayoutData } from './$types';

	let {
		children,
		data
	}: {
		children: Snippet;
		data: LayoutData;
	} = $props();

	const { versionInformation, warnings, user } = data;

	// The banner for each warning the backend reports, where a warning this frontend doesn't know is left out
	const warningItems: Record<string, BannerItem> = {
		'sqlite-on-networked-filesystem': {
			tone: 'warning',
			title: m.sqlite_network_storage_warning_title(),
			description: m.sqlite_network_storage_warning(),
			docsHref: 'https://pocket-id.org/docs/configuration/environment-variables#sqlite'
		},
		'database-migrated-by-newer-version': {
			tone: 'warning',
			title: m.newer_database_warning_title(),
			description: m.newer_database_warning()
		}
	};
	const warningBannerItems = warnings.flatMap((warning) => warningItems[warning] ?? []);

	const isAdmin = $derived(!!($userStore?.isAdmin || user?.isAdmin));
	const verificationPending = $derived(isEmailVerificationPending(user, $appConfigStore));
	const showUpdate = $derived(isAdmin && versionInformation.isUpToDate === false);
	const groups = $derived(
		navGroups({
			isAdmin,
			verificationPending,
			features: data.features,
			homePageUrl: $appConfigStore.homePageUrl
		})
	);
	const Shell = $derived(shells[appearance.saved.layout]);

	// List pages run gutter to gutter, the other pages keep the centered column
	const listPage = $derived(
		[
			'/settings/admin/users',
			'/settings/admin/user-groups',
			'/settings/admin/clients',
			'/settings/admin/claim-mappings',
			'/settings/admin/apis',
			'/settings/account/api-keys',
			'/settings/audit-log',
			'/settings/audit-log/global'
		].includes(page.route.id ?? '')
	);

	let mainEl: HTMLElement;

	// Only the first render after the sign-up card unfolded plays the shell's entrance
	const revealing = appReveal.pending;
	appReveal.pending = false;

	// SvelteKit moves the focus to the body on every navigation, which would send keyboard users back to the start of the sidebar
	onNavigate(({ type, complete }) => {
		const focused = document.activeElement;
		if (
			// Back and Forward scroll the sidebar to the row of the page, away from the focused one
			type === 'popstate' ||
			!(focused instanceof HTMLElement) ||
			!focused.matches(':focus-visible')
		) {
			return;
		}

		complete.then(
			() => {
				if (document.activeElement === document.body) {
					focused.focus({ preventScroll: true, focusVisible: true });
				}
			},
			// Another navigation took over and handles the focus itself
			() => {}
		);
	});

	// Only the content region crossfades between pages, so the shell never moves
	onNavigate((navigation) => {
		if (
			navigation.shallow ||
			!document.startViewTransition ||
			reducedMotion.current ||
			!navigation.to?.url.pathname.startsWith('/settings/') ||
			navigation.from?.url.pathname === navigation.to.url.pathname ||
			// Configuration tabs are routes, but switching them swaps only the tab content
			(navigation.to.route.id === '/settings/admin/application-configuration/[category]' &&
				navigation.from?.route.id === navigation.to.route.id)
		) {
			return;
		}

		// onNavigate runs after the load functions resolved, so the transition never delays the new page
		return new Promise((resolve) => {
			pageTransition.running = true;
			// The outgoing column fades out where it was instead of at the new page's scroll position
			mainEl.style.viewTransitionName = 'settings-content-old';
			const transition = document.startViewTransition(async () => {
				mainEl.style.viewTransitionName = '';
				resolve();
				await navigation.complete;
			});
			transition.finished.finally(() => (pageTransition.running = false));
		});
	});
</script>

<Tooltip.Provider>
	<div class={cn('contents', revealing && 'app-reveal')}>
		<Shell {groups} {versionInformation} {showUpdate}>
			<main
				bind:this={mainEl}
				class={cn(
					'settings-content mx-auto flex w-full flex-col gap-4 px-4 pt-6 pb-[calc(--spacing(20)+env(safe-area-inset-bottom))] sm:px-8 sm:pt-10 xl:px-10',
					!listPage && 'max-w-[calc(var(--col-content)+5rem)]'
				)}
			>
				<AttentionBanner items={warningBannerItems} />
				<!-- SvelteKit reuses the page when only the id changes, so a remount makes its state start from the new entity -->
				{#key page.params.id}
					{@render children()}
				{/key}
			</main>
		</Shell>
	</div>
	<CommandPalette
		{groups}
		features={verificationPending ? null : data.features}
		isAdmin={isAdmin && !verificationPending}
	/>
</Tooltip.Provider>
