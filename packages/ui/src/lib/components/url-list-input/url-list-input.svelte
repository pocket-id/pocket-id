<script lang="ts">
	import { Button } from '#lib/components/button/index.js';
	import { Input } from '#lib/components/input/index.js';
	import { getUiLabels } from '#lib/labels.js';
	import { cn } from '#lib/utils/style.js';
	import PlusIcon from '~icons/solar/add-circle-bold';
	import XIcon from '~icons/solar/close-linear';

	const labels = getUiLabels();

	let {
		urls = $bindable(),
		testIdPrefix = 'url',
		keepAtLeastOne = false,
		labelId
	}: {
		urls: string[];
		testIdPrefix?: string;
		keepAtLeastOne?: boolean;
		labelId?: string;
	} = $props();

	function removeUrl(index: number) {
		if (keepAtLeastOne && urls.length === 1) {
			urls = [''];
			return;
		}

		urls = urls.filter((_, urlIndex) => urlIndex !== index);
	}
</script>

<div>
	<div class="flex flex-col gap-y-2">
		{#each urls as url, i (i)}
			<div class="flex gap-x-2">
				<Input
					class="font-mono text-[13px] md:text-[13px]"
					data-testid={`${testIdPrefix}-${i + 1}`}
					aria-labelledby={labelId}
					type="text"
					inputmode="url"
					autocomplete="url"
					bind:value={urls[i]}
				/>
				<Button
					variant="ghost"
					size="icon"
					class={cn(
						'text-fg-muted size-9',
						keepAtLeastOne && urls.length === 1 && !url && 'invisible'
					)}
					aria-label={labels.removeUrl({ identifier: url || i + 1 })}
					onclick={() => removeUrl(i)}
				>
					<XIcon class="size-4" />
				</Button>
			</div>
		{/each}
	</div>
	<Button
		class="text-fg-muted -ms-2.5 mt-1"
		variant="ghost"
		size="sm"
		onclick={() => (urls = [...urls, ''])}
	>
		<PlusIcon class="me-1 size-4" />
		{urls.length === 0 ? labels.add() : labels.addAnother()}
	</Button>
</div>
