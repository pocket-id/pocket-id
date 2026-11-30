<script lang="ts">
	import { Button } from '@pocket-id/ui/button';
	import { Input } from '@pocket-id/ui/input';
	import ScopeIconPicker from '#lib/components/form/scope-icon-picker.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { ApiPermissionInput } from '#lib/types/api.type.ts';
	import PlusIcon from '~icons/solar/add-circle-bold';
	import XIcon from '~icons/solar/close-linear';
	import { tick } from 'svelte';

	let { permissions = $bindable() }: { permissions: ApiPermissionInput[] } = $props();

	const limit = 100;

	let editor = $state<HTMLElement>();

	// The empty state's button disappears once a row exists, so focus moves to the new row's key instead of falling back to the page
	async function add() {
		permissions = [...permissions, { key: '', name: '', description: '', icon: '' }];
		await tick();
		const keyInputs = editor?.querySelectorAll<HTMLInputElement>('[data-permission-key]');
		keyInputs?.item(keyInputs.length - 1).focus();
	}
</script>

<div class="flex flex-col gap-2">
	<div bind:this={editor} class="rounded-md border">
		{#if permissions.length === 0}
			<div class="text-control text-fg-muted flex min-h-(--row-2line) items-center gap-3 px-4">
				<Button variant="ghost" size="sm" onclick={add}>
					<PlusIcon />
					{m.add_permission()}
				</Button>
			</div>
		{:else}
			<div
				aria-hidden="true"
				class="text-caption text-fg-muted grid grid-cols-[var(--h-sm)_1fr_1fr_1.4fr_var(--h-xs)] gap-2 px-3 pt-2.5 font-medium max-md:hidden"
			>
				<span></span>
				<span>{m.key()}</span>
				<span>{m.name()}</span>
				<span>{m.description()}</span>
			</div>
			{#each permissions as permission, i (permission)}
				<div
					class="grid grid-cols-[var(--h-sm)_1fr_var(--h-xs)] items-center gap-2 border-b px-3 py-2 md:grid-cols-[var(--h-sm)_1fr_1fr_1.4fr_var(--h-xs)]"
				>
					<ScopeIconPicker class="size-(--h-sm)" bind:value={permission.icon} />
					<Input
						class="h-(--h-sm) font-mono"
						placeholder={m.key()}
						aria-label={m.key()}
						data-permission-key
						bind:value={permission.key}
					/>
					<Input
						class="h-(--h-sm) max-md:col-start-2"
						placeholder={m.name()}
						aria-label={m.name()}
						bind:value={permission.name}
					/>
					<Input
						class="h-(--h-sm) max-md:col-start-2"
						placeholder={m.description()}
						aria-label={m.description()}
						bind:value={permission.description}
					/>
					<Button
						variant="ghost"
						size="icon-xs"
						class="max-md:col-start-3 max-md:row-start-1"
						aria-label={m.remove_permission_name({ name: permission.key || String(i + 1) })}
						onclick={() => (permissions = permissions.filter((_, index) => index !== i))}
					>
						<XIcon />
					</Button>
				</div>
			{/each}
			<div class="px-2 py-1.5">
				<Button variant="ghost" size="sm" disabled={permissions.length >= limit} onclick={add}>
					<PlusIcon />
					{m.add_another()}
				</Button>
			</div>
		{/if}
	</div>
</div>
