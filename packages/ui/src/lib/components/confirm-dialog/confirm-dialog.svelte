<script lang="ts">
	import * as AlertDialog from '#lib/components/alert-dialog/index.js';
	import { getUiLabels } from '#lib/labels.js';
	import { clickGuard } from '#lib/utils/click-guard.js';
	import Trash2Icon from '~icons/solar/trash-bin-minimalistic-bold';
	import { confirmDialogStore } from './store.js';
	import { FormattedMessage } from '#lib/components/formatted-message/index.js';
	import { Button } from '#lib/components/button/index.js';

	const labels = getUiLabels();

	let busy = $state(false);
	let cancelButton = $state<HTMLButtonElement | null>(null);

	const confirm = $derived($confirmDialogStore.confirm);
	const Icon = $derived(confirm.icon ?? Trash2Icon);

	// The dialog stays open while an async action runs, so the confirm button can show its progress
	async function onConfirm() {
		busy = true;
		try {
			await confirm.action();
		} finally {
			busy = false;
			$confirmDialogStore.open = false;
		}
	}
</script>

<AlertDialog.Root
	bind:open={() => $confirmDialogStore.open, (open) => !busy && ($confirmDialogStore.open = open)}
>
	<AlertDialog.Content
		class="z-9999"
		overlayClass="z-9999"
		onOpenAutoFocus={(e) => {
			// Cancel takes focus, so Enter never confirms unless the confirm button was focused on purpose
			e.preventDefault();
			cancelButton?.focus();
		}}
	>
		<AlertDialog.Header>
			<AlertDialog.Title>{$confirmDialogStore.title}</AlertDialog.Title>
			<AlertDialog.Description>
				{#if typeof $confirmDialogStore.message === 'string'}
					{$confirmDialogStore.message}
				{:else}
					<FormattedMessage {...$confirmDialogStore.message} />
				{/if}
			</AlertDialog.Description>
		</AlertDialog.Header>
		<AlertDialog.Footer>
			<AlertDialog.Cancel bind:ref={cancelButton} disabled={busy}>
				{labels.cancel()}
			</AlertDialog.Cancel>
			<Button
				{@attach clickGuard}
				variant={confirm.destructive ? 'destructive' : 'default'}
				isLoading={busy}
				onclick={onConfirm}
			>
				{#if confirm.destructive}<Icon class="size-3.5" />{/if}
				{confirm.label ?? labels.confirm()}
			</Button>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
