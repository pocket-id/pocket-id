<script lang="ts">
	import * as Field from '@pocket-id/ui/field';
	import { Input } from '@pocket-id/ui/input';
	import * as Select from '@pocket-id/ui/select';
	import { Switch } from '@pocket-id/ui/switch';
	import { Textarea } from '@pocket-id/ui/textarea';
	import type { UserField } from '#lib/types/user-field.type.ts';

	let {
		field,
		value = $bindable(),
		readonly = false,
		error
	}: { field: UserField; value: string; readonly?: boolean; error?: string } = $props();

	const id = $props.id();
</script>

<Field.Field>
	<Field.Label optional={!field.required && !readonly} for={id}
		>{field.label ?? field.key}</Field.Label
	>
	<div class="flex flex-col gap-1.5">
		{#if field.type === 'boolean'}
			<Switch
				{id}
				disabled={readonly}
				checked={value === 'true'}
				onCheckedChange={(checked) => (value = String(checked))}
			/>
		{:else if field.type === 'select'}
			<Select.Root type="single" bind:value allowDeselect={!field.required} disabled={readonly}>
				<Select.Trigger {id} class="w-full" aria-invalid={!!error}>{value}</Select.Trigger>
				<Select.Content>
					{#each field.options ?? [] as option (option)}
						<Select.Item value={option} label={option} />
					{/each}
				</Select.Content>
			</Select.Root>
		{:else if field.type === 'multiline'}
			<Textarea {id} rows={4} {readonly} aria-invalid={!!error} bind:value />
		{:else}
			<Input {id} {readonly} aria-invalid={!!error} bind:value />
		{/if}
		{#if error}<Field.Error class="text-start">{error}</Field.Error>{/if}
	</div>
</Field.Field>
