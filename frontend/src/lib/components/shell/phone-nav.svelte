<script lang="ts">
	import { page } from '$app/state';
	import Logo from '#lib/components/logo.svelte';
	import * as UiDialog from '@pocket-id/ui/dialog';
	import { m } from '#lib/paraglide/messages.js';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import { commandPalette } from '#lib/stores/command-palette-store.svelte.ts';
	import { cn } from '@pocket-id/ui/utils';
	import { Dialog } from 'bits-ui';
	import CloseIcon from '~icons/solar/close-linear';
	import MenuIcon from '~icons/solar/hamburger-menu-linear';
	import CircleChevronUp from '~icons/solar/round-alt-arrow-up-linear';
	import Search from '~icons/solar/magnifier-linear';
	import AccountMenu from './account-menu.svelte';
	import { activeHref, type NavGroup } from './nav-items.ts';

	let {
		groups,
		version,
		newestVersion,
		class: className
	}: {
		groups: NavGroup[];
		version: string;
		newestVersion: string | null;
		// Overrides when the bar gives way to the shell's own navigation, which is from sm up by default
		class?: string;
	} = $props();

	let open = $state(false);
	const current = $derived(activeHref(groups, page.url.pathname));

	const ICON_BUTTON =
		'text-fg-muted hover:bg-fill-hover hover:text-fg focus-visible:outline-ring grid size-9 shrink-0 place-items-center rounded-sm outline-offset-[-2px] focus-visible:outline-2';
</script>

<Dialog.Root bind:open>
	<header
		data-slot="phone-top-bar"
		class={cn(
			'bg-sidebar sticky top-0 z-(--z-nav) flex h-[52px] items-center gap-2 ps-2 pe-4 [view-transition-name:phone-top-bar] sm:hidden',
			className
		)}
	>
		<Dialog.Trigger class={ICON_BUTTON} aria-label={m.menu()}>
			<MenuIcon class="size-5" />
		</Dialog.Trigger>
		<a
			href="/"
			class="focus-visible:outline-ring flex min-w-0 flex-1 items-center gap-2 rounded-sm focus-visible:outline-2 focus-visible:outline-offset-2"
		>
			<Logo class="size-6 shrink-0" />
			<span class="text-heading truncate">{$appConfigStore.appName}</span>
		</a>
		<AccountMenu variant="avatar" />
	</header>

	<Dialog.Portal>
		<UiDialog.Overlay />
		<Dialog.Content
			class="bg-sidebar text-fg shadow-overlay transition-motion fixed inset-y-0 start-0 z-(--z-overlay) flex w-[min(320px,calc(100%-56px))] flex-col border-e pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] duration-(--dur-slow) outline-none data-closed:-translate-x-full data-closed:duration-(--dur-base) data-closed:ease-in rtl:data-closed:translate-x-full starting:[translate:-100%_0] rtl:starting:[translate:100%_0]"
		>
			<Dialog.Title class="sr-only">{m.main()}</Dialog.Title>
			<div class="flex h-[52px] shrink-0 items-center gap-2 ps-4 pe-2">
				<Logo class="size-6 shrink-0" />
				<span class="text-heading min-w-0 flex-1 truncate">{$appConfigStore.appName}</span>
				<Dialog.Close class={ICON_BUTTON} aria-label={m.close()}>
					<CloseIcon class="size-5" />
				</Dialog.Close>
			</div>

			<!-- Search hands over to the command palette, which takes the whole screen on a phone -->
			<button
				type="button"
				aria-haspopup="dialog"
				onclick={() => {
					open = false;
					commandPalette.open = true;
				}}
				class="bg-fill-muted text-fg-muted focus-visible:outline-ring mx-3 flex h-10 shrink-0 items-center gap-2.5 rounded-md px-3 text-sm outline-offset-[-2px] focus-visible:outline-2"
			>
				<Search class="size-4" />
				{m.search_or_jump_to()}
			</button>

			<nav
				aria-label={m.main()}
				class="scroll-fade-y flex min-h-0 flex-1 flex-col overflow-y-auto px-3 pt-2 pb-4"
			>
				{#each groups as group (group.label)}
					<h2 class="text-fg-muted px-3 pt-4 pb-2 text-[13px] leading-[18px] font-semibold">
						{group.label}
					</h2>
					<ul class="flex flex-col gap-0.5">
						{#each group.items as item (item.href)}
							{const active = $derived(item.href === current)}
							<li>
								<a
									href={item.href}
									aria-current={active ? 'page' : undefined}
									onclick={() => (open = false)}
									class={cn(
										'focus-visible:outline-ring flex h-10 items-center gap-3 rounded-sm px-3 text-[15px] outline-offset-[-2px] transition-colors duration-(--dur-fast) focus-visible:outline-2',
										active ? 'bg-fill-selected font-semibold' : 'hover:bg-fill-hover font-medium'
									)}
								>
									<item.icon
										class={cn('size-5 shrink-0', active ? 'text-primary-control' : 'text-fg-muted')}
									/>
									<span class="min-w-0 truncate">{item.label}</span>
								</a>
							</li>
						{/each}
					</ul>
				{/each}
			</nav>

			<div class="shrink-0 px-3 pt-2 pb-3 shadow-[inset_0_1px_0_var(--border)]">
				{#if newestVersion}
					<a
						href="https://github.com/pocket-id/pocket-id/releases/latest"
						target="_blank"
						rel="noopener noreferrer"
						class="hover:bg-fill-hover focus-visible:outline-ring flex h-12 items-center gap-3 rounded-sm px-3 text-sm outline-offset-[-2px] focus-visible:outline-2"
					>
						<CircleChevronUp class="size-5 shrink-0" />
						<span class="flex min-w-0 flex-col">
							{m.update_available()}
							<span class="text-fg-muted truncate text-xs tabular-nums">
								Pocket ID {newestVersion}
							</span>
						</span>
					</a>
				{:else}
					<p class="text-fg-muted px-3 py-1 text-xs tabular-nums">{version}</p>
				{/if}
			</div>
		</Dialog.Content>
	</Dialog.Portal>
</Dialog.Root>
