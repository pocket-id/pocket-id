<script lang="ts">
	import * as Avatar from '#lib/components/avatar/index.js';
	import * as DropdownMenu from '#lib/components/dropdown-menu/index.js';
	import * as Tooltip from '#lib/components/tooltip/index.js';
	import { getUiLabels } from '#lib/labels.js';
	import { cn } from '#lib/utils/style.js';
	import LogOut from '~icons/solar/logout-2-bold';
	import type { NavProps } from './types.js';

	const labels = getUiLabels();

	let {
		variant,
		user,
		menu,
		onSignOut,
		version
	}: NavProps & {
		// row: the sidebar's account row; rail: the avatar at the foot of the rail; avatar: the phone top bar and the header of the layouts without a sidebar
		variant: 'row' | 'rail' | 'avatar';
	} = $props();

	let open = $state(false);
</script>

{#snippet avatar(user: NonNullable<NavProps['user']>, className: string)}
	<Avatar.Root class={className}>
		<Avatar.Image src={user.picture} alt="" />
		<Avatar.Fallback>{user.initial}</Avatar.Fallback>
	</Avatar.Root>
{/snippet}

{#if user}
	<DropdownMenu.Root bind:open>
		<Tooltip.Root disabled={open || variant !== 'rail'}>
			<Tooltip.Trigger>
				{#snippet child({ props: tooltipProps })}
					<DropdownMenu.Trigger {...tooltipProps}>
						{#snippet child({ props })}
							<button
								{...props}
								type="button"
								aria-label={variant === 'row' ? undefined : labels.accountMenu()}
								class={cn(
									'focus-visible:outline-ring flex items-center rounded-sm outline-offset-[-2px] focus-visible:outline-2',
									variant === 'row' &&
										'text-fg hover:bg-fill-hover data-[state=open]:bg-fill-selected h-9 w-full gap-2.5 px-2.5 text-start text-sm transition-colors duration-(--dur-fast) active:scale-(--press-scale)',
									variant === 'rail' &&
										'hover:bg-fill-hover data-[state=open]:bg-fill-selected size-9 justify-center',
									variant === 'avatar' && 'rounded-full'
								)}
							>
								{@render avatar(user, variant === 'avatar' ? 'size-8' : 'size-5')}
								{#if variant === 'row'}
									<span class="min-w-0 truncate">{user.name}</span>
								{/if}
							</button>
						{/snippet}
					</DropdownMenu.Trigger>
				{/snippet}
			</Tooltip.Trigger>
			<Tooltip.Content side="right">
				{user.name}{#if version}<span class="text-inverse-muted">· {version}</span>{/if}
			</Tooltip.Content>
		</Tooltip.Root>

		<DropdownMenu.Content
			class="bg-surface-raised w-60"
			side={variant === 'avatar' ? 'bottom' : 'top'}
			align={variant === 'avatar' ? 'end' : 'start'}
		>
			<div class="flex items-center gap-3 px-2 py-2">
				{@render avatar(user, 'size-10')}
				<div class="flex min-w-0 flex-col">
					<span class="truncate text-[13px] font-medium">{user.name}</span>
					<span class="text-fg-muted truncate text-xs">{user.email}</span>
				</div>
			</div>
			{#if menu}
				<DropdownMenu.Separator />
				{@render menu(variant === 'avatar')}
			{/if}
			<DropdownMenu.Separator />
			<DropdownMenu.Item onclick={onSignOut}>
				<LogOut class="rtl:-scale-x-100" />
				{labels.signOut()}
			</DropdownMenu.Item>
			<!-- The top bar layout has no sidebar foot to carry the version -->
			{#if variant === 'avatar' && version}
				<DropdownMenu.Separator />
				<p class="text-fg-muted px-2 py-1.5 text-xs tabular-nums">{version}</p>
			{/if}
		</DropdownMenu.Content>
	</DropdownMenu.Root>
{/if}
