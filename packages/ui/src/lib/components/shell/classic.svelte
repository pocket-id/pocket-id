<script lang="ts">
	import * as Tooltip from '#lib/components/tooltip/index.js';
	import { getUiLabels } from '#lib/labels.js';
	import { modKey } from '#lib/utils/keyboard.js';
	import { cn } from '#lib/utils/style.js';
	import ChevronDown from '~icons/solar/alt-arrow-down-linear';
	import Search from '~icons/solar/magnifier-linear';
	import CircleChevronUp from '~icons/solar/round-alt-arrow-up-linear';
	import { PersistedState } from 'runed';
	import { slide } from 'svelte/transition';
	import AccountMenu from './account-menu.svelte';
	import PhoneNav from './phone-nav.svelte';
	import type { NavGroup, ShellProps } from './types.js';

	const labels = getUiLabels();

	let { children, ...nav }: ShellProps = $props();
	const { groups, current, name, title, logo, update, onSearch } = $derived(nav);

	// The header and the nav share the page's gutter, so the logo and the first nav item start on the same line
	const COLUMN = 'mx-auto w-full max-w-[1720px]';

	const ROW =
		'focus-visible:outline-ring flex w-full items-center rounded-sm px-3 py-1.5 text-sm outline-offset-[-2px] transition-colors duration-(--dur-fast) focus-visible:outline-2';
	const rowColor = (active: boolean) =>
		active
			? 'bg-surface text-fg font-medium shadow-[0_0_0_1px_var(--border)]'
			: 'text-fg-muted hover:bg-fill-hover hover:text-fg';

	// Every group after the first folds under its label, which starts open while it holds the current page
	const openGroups = new PersistedState<Record<string, boolean>>('classic-nav-open', {});
	const isOpen = (group: NavGroup) =>
		openGroups.current[group.label] ?? group.items.some((i) => i.href === current);
</script>

<!-- Header and nav sit on the background, and the page is one card on it, like the cards that framed every section in v2 -->
<div class="classic bg-surface flex min-h-dvh flex-col lg:bg-(--shell-bg)">
	<header class="hidden pt-3 lg:block">
		<div class="flex h-16 items-center justify-between gap-4 px-8 xl:px-10 {COLUMN}">
			<a
				href="/"
				class="focus-visible:outline-ring flex min-w-0 items-center rounded-sm transition-opacity hover:opacity-80 focus-visible:outline-2 focus-visible:outline-offset-2"
			>
				{@render logo('size-8 shrink-0')}
				<span aria-hidden="true" class="bg-border ms-2 me-3 h-5 w-px shrink-0"></span>
				<span class="font-display text-display-s truncate">{title ?? name}</span>
			</a>
			<div class="flex items-center gap-4">
				{#if onSearch}
					<Tooltip.Root>
						<Tooltip.Trigger>
							{#snippet child({ props })}
								<button
									{...props}
									type="button"
									aria-label={labels.searchOrJumpTo()}
									aria-haspopup="dialog"
									onclick={onSearch}
									class="text-fg-muted hover:bg-fill-hover hover:text-fg focus-visible:outline-ring grid size-9 place-items-center rounded-sm outline-offset-[-2px] transition-colors duration-(--dur-fast) focus-visible:outline-2"
								>
									<Search class="size-[18px]" />
								</button>
							{/snippet}
						</Tooltip.Trigger>
						<Tooltip.Content side="bottom">
							{labels.searchOrJumpTo()}<span class="text-inverse-muted">{modKey}K</span>
						</Tooltip.Content>
					</Tooltip.Root>
				{/if}
				<AccountMenu {...nav} variant="avatar" />
			</div>
		</div>
	</header>
	<!-- The nav column needs more room than the other shells' rail, so the phone bar stays until the nav fits beside a readable page -->
	<PhoneNav {...nav} class="sm:flex lg:hidden" />
	<div class="flex flex-1 gap-6 lg:px-8 lg:pb-8 xl:gap-8 xl:px-10 {COLUMN}">
		<nav
			aria-label={labels.main()}
			class="sticky top-6 hidden w-[200px] shrink-0 flex-col gap-2 self-start lg:flex xl:w-[250px]"
		>
			{#each groups as group, gi (group.label)}
				{#if gi === 0}
					{#each group.items as item (item.href)}
						{const active = $derived(item.href === current)}
						<a
							href={item.href}
							aria-current={active ? 'page' : undefined}
							class={cn(ROW, rowColor(active))}
						>
							{item.label}
						</a>
					{/each}
				{:else}
					{const open = $derived(isOpen(group))}
					<div>
						<button
							type="button"
							aria-expanded={open}
							onclick={() => (openGroups.current[group.label] = !open)}
							class={cn(ROW, rowColor(false), 'justify-between')}
						>
							{group.label}
							<ChevronDown
								class={cn(
									'size-4 transition-transform duration-(--dur-fast)',
									open && 'rotate-180'
								)}
							/>
						</button>
						{#if open}
							<ul class="ms-2 border-s ps-2" transition:slide={{ duration: 120 }}>
								{#each group.items as item (item.href)}
									{const active = $derived(item.href === current)}
									<li class="my-1">
										<a
											href={item.href}
											aria-current={active ? 'page' : undefined}
											class={cn(ROW, rowColor(active))}
										>
											{item.label}
										</a>
									</li>
								{/each}
							</ul>
						{/if}
					</div>
				{/if}
			{/each}
			{#if update}
				<a
					href={update.href}
					target="_blank"
					rel="noopener noreferrer"
					title={update.version}
					class={cn(ROW, rowColor(false), 'gap-2')}
				>
					<CircleChevronUp class="size-4 shrink-0" />
					{labels.updateAvailable()}
				</a>
			{/if}
		</nav>
		<div class="lg:bg-surface flex min-w-0 flex-1 flex-col lg:rounded-2xl lg:border">
			{@render children()}
		</div>
	</div>
</div>

<style>
	/* The body carries the background so the overscroll bounce reveals it instead of the surface */
	@media (width >= 64rem) {
		:global(body:has(.classic)) {
			background: var(--shell-bg);
		}
	}
</style>
