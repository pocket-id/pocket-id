<script lang="ts">
	import { FormattedMessage } from '#lib/components/formatted-message/index.js';
	import { Button } from '#lib/components/button/index.js';
	import * as Select from '#lib/components/select/index.js';
	import { getUiLabels } from '#lib/labels.js';
	import ChevronLeftIcon from '~icons/solar/alt-arrow-left-linear';
	import ChevronRightIcon from '~icons/solar/alt-arrow-right-linear';

	const labels = getUiLabels();

	let {
		pagination,
		onPageChange,
		onPageSizeChange,
		pageSizes = [20, 50, 100]
	}: {
		pagination?: {
			totalPages: number;
			totalItems: number;
			currentPage: number;
			itemsPerPage: number;
		};
		onPageChange: (page: number) => void;
		onPageSizeChange: (size: number) => void;
		pageSizes?: number[];
	} = $props();

	const totalItems = $derived(pagination?.totalItems ?? 0);
	const currentPage = $derived(pagination?.currentPage ?? 1);
	const perPage = $derived(pagination?.itemsPerPage ?? pageSizes[0]);
	const totalPages = $derived(pagination?.totalPages ?? 1);
	const from = $derived(totalItems ? (currentPage - 1) * perPage + 1 : 0);
	const to = $derived(Math.min(totalItems, currentPage * perPage));

	const fitsSmallestPage = $derived(totalItems <= Math.min(...pageSizes));
</script>

{#if pagination && !fitsSmallestPage}
	<nav
		aria-label={labels.pagination()}
		class="text-control flex min-h-(--row) items-center gap-3 pt-2"
	>
		<span class="text-fg-muted flex min-w-0 flex-wrap items-center gap-1">
			<span role="status" class="[&_b]:text-fg pe-1 tabular-nums [&_b]:font-medium">
				<FormattedMessage
					message={labels.paginationRange}
					inputs={{ from, to, total: totalItems }}
				/>
			</span>
			<span class="flex items-center gap-1 max-sm:hidden">
				<span aria-hidden="true">·</span>
				<Select.Root
					type="single"
					value={String(perPage)}
					onValueChange={(v) => onPageSizeChange(Number(v))}
				>
					<Select.Trigger variant="ghost" class="text-fg-muted" aria-label={labels.pageSize()}>
						{labels.perPage({ count: perPage })}
					</Select.Trigger>
					<Select.Content>
						{#each pageSizes as size (size)}
							<Select.Item value={String(size)} label={labels.perPage({ count: size })} />
						{/each}
					</Select.Content>
				</Select.Root>
			</span>
		</span>
		{#if totalPages > 1}
			<span class="ms-auto flex gap-2">
				<Button
					variant="secondary"
					size="sm"
					class="max-sm:px-2"
					disabled={currentPage <= 1}
					onclick={() => onPageChange(currentPage - 1)}
				>
					<ChevronLeftIcon class="rtl:-scale-x-100" />
					<span class="max-sm:sr-only">{labels.previous()}</span>
				</Button>
				<Button
					variant="secondary"
					size="sm"
					class="max-sm:px-2"
					disabled={currentPage >= totalPages}
					onclick={() => onPageChange(currentPage + 1)}
				>
					<span class="max-sm:sr-only">{labels.next()}</span>
					<ChevronRightIcon class="rtl:-scale-x-100" />
				</Button>
			</span>
		{/if}
	</nav>
{/if}
