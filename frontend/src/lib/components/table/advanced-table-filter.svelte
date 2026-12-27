<script lang="ts">
	import { Button } from '@pocket-id/ui/button';
	import * as Command from '@pocket-id/ui/command';
	import * as Popover from '@pocket-id/ui/popover';
	import * as Select from '@pocket-id/ui/select';
	import { m } from '#lib/paraglide/messages.js';
	import CheckIcon from '~icons/solar/check-linear';
	import ChevronDownIcon from '~icons/solar/alt-arrow-down-linear';
	import XIcon from '~icons/solar/close-linear';

	let {
		title,
		options,
		value,
		onChange
	}: {
		title: string;
		options: { label: string; value: string | boolean }[];
		value?: string | boolean;
		onChange: (value?: string | boolean) => void;
	} = $props();

	// Select values are strings, so "Any" needs a sentinel that no option value uses
	const ANY = '__any';

	// Longer lists get a search field, which Select can't hold
	const SEARCH_THRESHOLD = 10;

	// Rendering thousands of options at once freezes the page, so more of them follow as the list is scrolled
	const OPTIONS_PER_STEP = 100;

	const testId = $derived(`facet-${title.toLowerCase()}`);
	const selected = $derived(options.find((o) => o.value === value));
	const valueLabel = $derived(selected?.label ?? m.any());

	let open = $state(false);
	let search = $state('');
	const filteredOptions = $derived(
		options.filter((o) => o.label.toLowerCase().includes(search.trim().toLowerCase()))
	);

	const anyCount = $derived(search.trim() ? 0 : 1);

	let list = $state<HTMLElement | null>(null);
	let shownCount = $state(OPTIONS_PER_STEP);

	// Every search starts at the top of its results again, because a list that stays scrolled to its end could not be scrolled any further to show more
	function showFirstOptions() {
		shownCount = OPTIONS_PER_STEP;
		list?.scrollTo({ top: 0 });
	}

	// Starts well before the end, because fast arrow keys would otherwise reach it before more options are rendered
	function showMoreNearEnd({ currentTarget }: { currentTarget: HTMLElement }) {
		const hiddenBelow =
			currentTarget.scrollHeight - currentTarget.scrollTop - currentTarget.clientHeight;
		if (hiddenBelow < 1000 && shownCount < filteredOptions.length) {
			shownCount += OPTIONS_PER_STEP;
		}
	}

	function choose(value?: string | boolean) {
		onChange(value);
		open = false;
	}
</script>

{#snippet triggerLabel()}
	<span class="text-fg-muted">{m.filter_name_label({ name: title })}</span>
	<span class={selected ? 'text-fg font-medium' : 'text-fg-muted'}>{valueLabel}</span>
{/snippet}

{#snippet checkSlot(checked: boolean)}
	<span class="flex size-4 items-center justify-center">
		{#if checked}<CheckIcon class="text-primary-control" />{/if}
	</span>
{/snippet}

<span class="inline-flex shrink-0 items-center gap-0.5">
	{#if options.length > SEARCH_THRESHOLD}
		<Popover.Root
			bind:open
			onOpenChange={(o) => {
				if (!o) return;
				search = '';
				showFirstOptions();
			}}
		>
			<Popover.Trigger
				aria-label={m.facet_filter_label({ name: title, value: valueLabel })}
				data-testid={`${testId}-trigger`}
				class="hover:bg-fill-hover aria-expanded:bg-fill-selected focus-visible:outline-ring text-control flex h-7 items-center gap-1 rounded-xs ps-2 pe-1.5 whitespace-nowrap transition-colors duration-(--dur-fast) focus-visible:outline-2 focus-visible:outline-offset-2"
			>
				{@render triggerLabel()}
				<ChevronDownIcon class="text-fg-muted size-3" />
			</Popover.Trigger>
			<Popover.Content align="start" class="w-64 p-0">
				<Command.Root shouldFilter={false}>
					<Command.Input bind:value={search} oninput={showFirstOptions} placeholder={m.search()} />
					<Command.List bind:ref={list} class="mt-1" onscroll={showMoreNearEnd}>
						<Command.Empty>{m.no_items_found()}</Command.Empty>
						{#if anyCount}
							<Command.Item
								value={ANY}
								aria-posinset={1}
								aria-setsize={filteredOptions.length + 1}
								onSelect={() => choose(undefined)}
								data-testid={`${testId}-option-any`}
							>
								{@render checkSlot(!selected)}
								{m.any()}
							</Command.Item>
						{/if}
						{#each filteredOptions.slice(0, shownCount) as option, index (option.value)}
							<Command.Item
								value={String(option.value)}
								aria-posinset={index + 1 + anyCount}
								aria-setsize={filteredOptions.length + anyCount}
								onSelect={() => choose(option.value)}
								data-testid={`${testId}-option-${String(option.value)}`}
							>
								{@render checkSlot(option === selected)}
								<span class="truncate">{option.label}</span>
							</Command.Item>
						{/each}
					</Command.List>
				</Command.Root>
			</Popover.Content>
		</Popover.Root>
	{:else}
		<Select.Root
			type="single"
			value={selected ? String(selected.value) : ANY}
			onValueChange={(v) => onChange(options.find((o) => String(o.value) === v)?.value)}
		>
			<Select.Trigger
				variant="ghost"
				aria-label={m.facet_filter_label({ name: title, value: valueLabel })}
				data-testid={`${testId}-trigger`}
			>
				{@render triggerLabel()}
			</Select.Trigger>
			<Select.Content align="start">
				<Select.Item value={ANY} label={m.any()} data-testid={`${testId}-option-any`} />
				{#each options as option (option.value)}
					<Select.Item
						value={String(option.value)}
						label={option.label}
						data-testid={`${testId}-option-${String(option.value)}`}
					/>
				{/each}
			</Select.Content>
		</Select.Root>
	{/if}
	{#if selected}
		<Button
			variant="ghost"
			size="icon-xs"
			class="size-5 max-sm:hidden"
			aria-label={m.clear_name_filter({ name: title })}
			onclick={() => onChange(undefined)}
		>
			<XIcon class="size-3" />
		</Button>
	{/if}
</span>
