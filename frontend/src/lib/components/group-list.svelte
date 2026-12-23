<script lang="ts">
	import ClientAvatar from '#lib/components/client-avatar.svelte';
	import { Badge } from '@pocket-id/ui/badge';
	import { Button } from '@pocket-id/ui/button';
	import { cn } from '@pocket-id/ui/utils';
	import { m } from '#lib/paraglide/messages.js';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import type { UserGroupMinimal } from '#lib/types/user-group.type.ts';
	import XIcon from '~icons/solar/close-linear';

	let {
		groups,
		empty,
		remove,
		class: className
	}: {
		groups: UserGroupMinimal[];
		empty: string;
		// Leaving it out makes the list read-only
		remove?: {
			label: (group: UserGroupMinimal) => string;
			action: (group: UserGroupMinimal) => void;
		};
		class?: string;
	} = $props();

	// The slug is only worth showing when it differs from what the name already suggests
	const slug = (group: UserGroupMinimal) =>
		group.name !== group.friendlyName.toLowerCase() ? group.name : undefined;
</script>

<ul class={cn('border-t', className)}>
	{#each groups as group (group.id)}
		<li class="flex min-h-(--row-2line) items-center gap-3 border-b py-2 ps-4 pe-2">
			<ClientAvatar id={group.id} name={group.friendlyName} hasLogo={false} size={24} />
			<span class="flex min-w-0 flex-1 items-center gap-2">
				<a
					href="/settings/admin/user-groups/{group.id}"
					class="text-control text-fg focus-visible:outline-ring truncate rounded-xs font-medium hover:underline focus-visible:outline-2 focus-visible:outline-offset-2"
				>
					{group.friendlyName}
				</a>
				{#if slug(group)}
					<span
						class="text-mono-s text-fg-muted max-w-fit min-w-[6ch] flex-1 truncate font-mono max-sm:hidden"
					>
						{slug(group)}
					</span>
				{/if}
				{#if group.ldapId && $appConfigStore.ldapEnabled}<Badge>{m.ldap()}</Badge>{/if}
			</span>
			<span class="text-caption text-fg-muted shrink-0">
				{m.members_count({ count: group.userCount })}
			</span>
			{#if remove}
				<Button
					variant="ghost"
					size="icon-xs"
					aria-label={remove.label(group)}
					onclick={() => remove.action(group)}
				>
					<XIcon />
				</Button>
			{/if}
		</li>
	{:else}
		<li class="text-control text-fg-muted flex min-h-(--row-2line) items-center border-b px-4">
			{empty}
		</li>
	{/each}
</ul>
