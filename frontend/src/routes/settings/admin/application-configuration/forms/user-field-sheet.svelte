<script lang="ts">
	import FormInput from '#lib/components/form/form-input.svelte';
	import { Button } from '@pocket-id/ui/button';
	import { Checkbox } from '@pocket-id/ui/checkbox';
	import * as Field from '@pocket-id/ui/field';
	import { Input } from '@pocket-id/ui/input';
	import * as Select from '@pocket-id/ui/select';
	import * as Sheet from '@pocket-id/ui/sheet';
	import { m } from '#lib/paraglide/messages.js';
	import type { UserField, UserFieldAccess, UserFieldType } from '#lib/types/user-field.type.ts';
	import { accessOf, BUILTIN_KEYS } from '#lib/utils/user-field-util.ts';
	import { preventDefault } from '#lib/utils/event-util.ts';
	import PlusIcon from '~icons/solar/add-circle-bold';
	import XIcon from '~icons/solar/close-linear';
	import { untrack } from 'svelte';

	let {
		open = $bindable(),
		field,
		otherKeys,
		onSave
	}: {
		open: boolean;
		// The field being edited, or null to add one
		field: UserField | null;
		// The keys of the other custom fields, which this key must not repeat
		otherKeys: string[];
		onSave: (field: UserField) => void;
	} = $props();

	const formId = $props.id();
	const textual = (type: UserFieldType) => type === 'text' || type === 'multiline';

	let key = $state({ value: '', error: null as string | null });
	let label = $state({ value: '', error: null as string | null });
	let type = $state<UserFieldType>('text');
	let options = $state<string[]>([]);
	let optionsError = $state<string | null>(null);
	let required = $state(false);
	let userAccess = $state<UserFieldAccess>('hidden');
	let pattern = $state({ value: '', error: null as string | null });
	let maxLength = $state({ value: '', error: null as string | null });

	const typeLabels: Record<UserFieldType, () => string> = {
		text: m.field_type_text,
		multiline: m.field_type_multiline,
		boolean: m.field_type_boolean,
		select: m.field_type_select
	};
	const accessLabels: Record<UserFieldAccess, () => string> = {
		hidden: m.user_access_hidden,
		readonly: m.user_access_readonly,
		editable: m.user_access_editable
	};

	// Every opening starts from the field as it is
	$effect(() => {
		if (!open) return;
		untrack(() => {
			key = { value: field?.key ?? '', error: null };
			label = { value: field?.label ?? '', error: null };
			type = field?.type ?? 'text';
			options = [...(field?.options ?? [''])];
			optionsError = null;
			required = !!field?.required;
			userAccess = field ? accessOf(field) : 'hidden';
			pattern = { value: field?.pattern ?? '', error: null };
			maxLength = { value: field?.maxLength ? String(field.maxLength) : '', error: null };
		});
	});

	function submit() {
		const trimmedKey = key.value.trim();
		key.error =
			!trimmedKey || /\s/.test(trimmedKey)
				? m.enter_a_field_key()
				: otherKeys.includes(trimmedKey) || (BUILTIN_KEYS as readonly string[]).includes(trimmedKey)
					? m.field_key_taken()
					: null;
		label.error = label.value.trim() ? null : m.enter_a_field_label();
		const cleanOptions = options.map((o) => o.trim()).filter(Boolean);
		optionsError =
			type === 'select' &&
			(!cleanOptions.length || new Set(cleanOptions).size < cleanOptions.length)
				? m.add_at_least_one_option()
				: null;
		maxLength.error =
			textual(type) && maxLength.value.trim() && !/^[1-9]\d*$/.test(maxLength.value.trim())
				? m.enter_a_whole_number()
				: null;
		if (key.error || label.error || optionsError || maxLength.error) return;

		// Only what the server accepts for the type is sent, and a field that is not shown can't be required
		onSave({
			key: trimmedKey,
			label: label.value.trim(),
			type,
			...(required && userAccess === 'editable' && { required: true }),
			userAccess,
			...(type === 'select' && { options: cleanOptions }),
			...(textual(type) && pattern.value.trim() && { pattern: pattern.value.trim() }),
			...(textual(type) && maxLength.value.trim() && { maxLength: Number(maxLength.value) })
		});
		open = false;
	}
</script>

<Sheet.Root bind:open>
	<Sheet.Content title={field ? m.edit_field() : m.add_field()}>
		<form id={formId} onsubmit={preventDefault(submit)} class="flex flex-col gap-6">
			<FormInput
				label={m.field_label()}
				description={m.field_label_helper()}
				autocomplete="off"
				bind:input={label}
			/>
			<FormInput
				label={m.field_key()}
				description={m.field_key_helper()}
				placeholder="department"
				autocomplete="off"
				inputClass="font-mono"
				bind:input={key}
			/>

			<Field.Field>
				<Field.Label for="{formId}-type">{m.field_type()}</Field.Label>
				<Select.Root type="single" bind:value={type}>
					<Select.Trigger id="{formId}-type" class="w-full">{typeLabels[type]()}</Select.Trigger>
					<Select.Content>
						{#each Object.keys(typeLabels) as option (option)}
							<Select.Item value={option} label={typeLabels[option as UserFieldType]()} />
						{/each}
					</Select.Content>
				</Select.Root>
			</Field.Field>

			{#if type === 'select'}
				<Field.Set>
					<Field.Legend variant="label" class="mb-0">{m.field_options()}</Field.Legend>
					{#if optionsError}
						<Field.Error>{optionsError}</Field.Error>
					{/if}
					<div class="flex flex-col gap-2">
						{#each options as _, i (i)}
							<div class="flex items-center gap-2">
								<Input
									aria-label={m.field_options()}
									autocomplete="off"
									aria-invalid={!!optionsError}
									bind:value={options[i]}
									oninput={() => (optionsError = null)}
								/>
								<Button
									type="button"
									variant="ghost"
									size="icon-xs"
									aria-label={m.remove_option_number({ number: i + 1 })}
									onclick={() => (options = options.filter((_, j) => j !== i))}
								>
									<XIcon />
								</Button>
							</div>
						{/each}
						<div>
							<Button
								type="button"
								variant="ghost"
								size="sm"
								onclick={() => (options = [...options, ''])}
							>
								<PlusIcon />
								{m.add_option()}
							</Button>
						</div>
					</div>
				</Field.Set>
			{:else if textual(type)}
				<FormInput
					label={m.field_pattern()}
					description={m.field_pattern_helper()}
					placeholder={'^[A-Z]{2}$'}
					autocomplete="off"
					inputClass="font-mono"
					optional
					bind:input={pattern}
				/>
				<FormInput
					label={m.field_max_length()}
					autocomplete="off"
					optional
					bind:input={maxLength}
				/>
			{/if}

			<Field.Field>
				<Field.Label for="{formId}-access">{m.people_can()}</Field.Label>
				<Select.Root
					type="single"
					bind:value={userAccess}
					onValueChange={(v) => v !== 'editable' && (required = false)}
				>
					<Select.Trigger id="{formId}-access" class="w-full">
						{accessLabels[userAccess]()}
					</Select.Trigger>
					<Select.Content>
						{#each Object.keys(accessLabels) as option (option)}
							<Select.Item value={option} label={accessLabels[option as UserFieldAccess]()} />
						{/each}
					</Select.Content>
				</Select.Root>
			</Field.Field>

			<label class="text-control text-fg flex items-center gap-3">
				<Checkbox bind:checked={required} disabled={userAccess !== 'editable'} />
				{m.field_required()}
			</label>
		</form>
		{#snippet footer()}
			<Button variant="ghost" onclick={() => (open = false)}>{m.cancel()}</Button>
			<Button type="submit" form={formId}>{field ? m.done() : m.add_field()}</Button>
		{/snippet}
	</Sheet.Content>
</Sheet.Root>
