<script lang="ts">
	import ScopeIcon from '#lib/components/scope-icon.svelte';
	import * as Command from '@pocket-id/ui/command';
	import { filledFieldClass } from '@pocket-id/ui/input';
	import * as Popover from '@pocket-id/ui/popover';
	import { cn } from '@pocket-id/ui/utils';
	import { m } from '#lib/paraglide/messages.js';

	let {
		value = $bindable(),
		id,
		class: className
	}: {
		// The Solar icon name, or an empty string for the default key
		value: string;
		id?: string;
		class?: string;
	} = $props();

	// Each shown icon is its own request, so the grid stops here and a search narrows it down
	const limit = 60;

	// Without a search the grid offers what scopes usually stand for: people, data, apps, actions and money
	const suggested = [
		'',
		'user-rounded',
		'users-group-rounded',
		'user-id',
		'letter',
		'inbox',
		'chat-round-dots',
		'notebook',
		'calendar',
		'checklist-minimalistic',
		'notes',
		'document-text',
		'folder-with-files',
		'gallery',
		'videocamera-record',
		'music-note-2',
		'cloud',
		'database',
		'server',
		'code-square',
		'settings',
		'bell',
		'shield-keyhole',
		'lock-keyhole',
		'eye',
		'pen-new-square',
		'trash-bin-minimalistic',
		'share-circle',
		'upload-minimalistic',
		'download-minimalistic',
		'history',
		'card',
		'wallet',
		'bill-list',
		'cart-large-2',
		'chart-2',
		'global',
		'link-round',
		'home-smile',
		'map-point',
		'smartphone'
	];

	let open = $state(false);
	let search = $state('');
	let icons = $state<[name: string, category: string][]>([]);

	const label = (name: string) => (name ? name.replaceAll('-', ' ') : m.scope_icon_default());
	const matches = $derived.by(() => {
		const words = search.trim().toLowerCase().split(/\s+/);
		return icons
			.filter(([name, category]) => {
				const text = `${name.replaceAll('-', ' ')} ${category.toLowerCase()}`;
				return words.every((word) => text.includes(word));
			})
			.map(([name]) => name);
	});
	// The picked icon stays visible even when it isn't a suggestion
	const options = $derived(
		search.trim() ? matches : suggested.includes(value) ? suggested : [...suggested, value]
	);

	// The names of all icons only load once an admin opens the picker, since only a search needs them
	async function onOpenChange(isOpen: boolean) {
		if (!isOpen) return;
		search = '';
		if (icons.length === 0) icons = (await import('virtual:scope-icon-names')).default;
	}
</script>

<Popover.Root bind:open {onOpenChange}>
	<Popover.Trigger {id}>
		{#snippet child({ props })}
			<button
				{...props}
				type="button"
				class={cn(
					filledFieldClass,
					'text-fg-muted flex size-(--h-md) shrink-0 items-center justify-center rounded-sm',
					className
				)}
				aria-label={m.scope_icon_picker_label({ icon: label(value) })}
			>
				<ScopeIcon name={value} class="size-4" />
			</button>
		{/snippet}
	</Popover.Trigger>
	<Popover.Content class="w-auto p-0" align="start">
		<Command.Root shouldFilter={false} columns={6}>
			<Command.Input bind:value={search} placeholder={m.search()} />
			<Command.Empty>{m.no_items_found()}</Command.Empty>
			<Command.List>
				<div class="grid grid-cols-6 gap-1 p-1">
					{#each options.slice(0, limit) as name (name)}
						<!-- The check mark of command items is the only direct svg child, so hiding it leaves the icon -->
						<Command.Item
							value={name || 'default'}
							title={label(name)}
							aria-label={label(name)}
							aria-checked={name === value}
							data-checked={name === value}
							class="data-[checked=true]:bg-fill-selected size-10 justify-center px-0 [&>svg]:hidden"
							onSelect={() => {
								value = name;
								open = false;
							}}
						>
							<span class="flex"><ScopeIcon {name} class="size-5" /></span>
						</Command.Item>
					{/each}
				</div>
				{#if !search.trim() || options.length > limit}
					<p class="text-caption text-fg-muted px-2.5 pt-1 pb-2">
						{m.scope_icon_search_for_more()}
					</p>
				{/if}
			</Command.List>
		</Command.Root>
	</Popover.Content>
</Popover.Root>
