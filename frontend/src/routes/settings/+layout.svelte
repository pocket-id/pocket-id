<script lang="ts">
	import { onNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import { AttentionBanner, type BannerItem } from '@pocket-id/ui/attention-banner';
	import CommandPalette from '#lib/components/shell/command-palette.svelte';
	import { navGroups } from '#lib/components/shell/nav-items.ts';
	import { appearance } from '#lib/components/appearance/appearance.svelte.ts';
	import Logo from '#lib/components/logo.svelte';
	import AccountMenuItems from '#lib/components/shell/account-menu-items.svelte';
	import McpServerDialog from '#lib/components/shell/mcp-server-dialog.svelte';
	import { activeHref, Shell } from '@pocket-id/ui/shell';
	import * as Tooltip from '@pocket-id/ui/tooltip';
	import { m } from '#lib/paraglide/messages.js';
	import { appReveal } from '#lib/stores/app-reveal-store.svelte.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import { commandPalette } from '#lib/stores/command-palette-store.svelte.ts';
	import userStore from '#lib/stores/user-store.ts';
	import { cachedBackgroundImage, cachedProfilePicture } from '#lib/utils/cached-asset-util.ts';
	import { signOut } from '#lib/utils/sign-out-util.ts';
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

	let shell: Shell;
	let mcpServerOpen = $state(false);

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

	onNavigate((navigation) => {
		if (
			navigation.shallow ||
			!navigation.to?.url.pathname.startsWith('/settings/') ||
			navigation.from?.url.pathname === navigation.to.url.pathname ||
			// Configuration tabs are routes, but switching them swaps only the tab content
			(navigation.to.route.id === '/settings/admin/application-configuration/[category]' &&
				navigation.from?.route.id === navigation.to.route.id)
		) {
			return;
		}

		// onNavigate runs after the load functions resolved, so the transition never delays the new page
		return shell.crossfade(navigation.complete);
	});
</script>

<Tooltip.Provider>
	<div class={cn('contents', revealing && 'app-reveal')}>
		<Shell
			bind:this={shell}
			layout={appearance.saved.layout}
			{groups}
			current={activeHref(groups, page.url.pathname)}
			name={$appConfigStore.appName}
			title={m.settings()}
			background={cachedBackgroundImage.getUrl()}
			user={
				$userStore && {
					name: $userStore.displayName || $userStore.username,
					email: $userStore.email,
					picture: cachedProfilePicture.getUrl($userStore.id),
					initial: $userStore.firstName?.[0]
				}
			}
			version="Pocket ID {versionInformation.currentVersion}"
			update={
				showUpdate
					? {
							version: `Pocket ID ${versionInformation.newestVersion}`,
							href: 'https://github.com/pocket-id/pocket-id/releases/latest'
						}
					: undefined
			}
			wide={listPage}
			onSearch={() => (commandPalette.open = true)}
			onSignOut={signOut}
		>
			{#snippet logo(className)}
				<Logo class={className} />
			{/snippet}
			{#snippet menu(inline)}
				<AccountMenuItems {inline} onOpenMcpServer={() => (mcpServerOpen = true)} />
			{/snippet}
			<AttentionBanner items={warningBannerItems} />
			<!-- SvelteKit reuses the page when only the id changes, so a remount makes its state start from the new entity -->
			{#key page.params.id}
				{@render children()}
			{/key}
		</Shell>
	</div>
	<McpServerDialog bind:open={mcpServerOpen} />
	<CommandPalette
		{groups}
		features={verificationPending ? null : data.features}
		isAdmin={isAdmin && !verificationPending}
	/>
</Tooltip.Provider>
