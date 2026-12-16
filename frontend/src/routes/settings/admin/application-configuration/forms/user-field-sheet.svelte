<script lang="ts">
	import FormInput from '#lib/components/form/form-input.svelte';
	import { Button } from '@pocket-id/ui/button';
	import { Checkbox } from '@pocket-id/ui/checkbox';
	import * as Field from '@pocket-id/ui/field';
	import { Input } from '@pocket-id/ui/input';
	import * as Select from '@pocket-id/ui/select';
	import * as Sheet from '@pocket-id/ui/sheet';
	import OptionSelect from '#lib/components/form/option-select.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import UserGroupService from '#lib/services/user-group-service.ts';
	import type { UserGroupMinimal } from '#lib/types/user-group.type.ts';
	import type { UserField, UserFieldAccess, UserFieldType } from '#lib/types/user-field.type.ts';
	import { accessOf, BUILTIN_KEYS } from '#lib/utils/user-field-util.ts';
	import { axiosErrorToast } from '#lib/utils/error-util.ts';
	import { preventDefault } from '#lib/utils/event-util.ts';
	import PickerDialog, { groupsConfirmLabel } from '../../user-groups/picker-dialog.svelte';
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
		// The field being edited, or null to add one, a built-in only has its group overrides edited
		field: UserField | null;
		// The keys of the other custom fields, which this key must not repeat
		otherKeys: string[];
		onSave: (field: UserField) => void;
	} = $props();

	const formId = $props.id();
	const userGroupService = new UserGroupService();
	const builtin = $derived(!!field && (BUILTIN_KEYS as readonly string[]).includes(field.key));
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
	let groupAccess = $state<NonNullable<UserField['groupAccess']>>([]);
	let groupNames = $state<Record<string, string>>({});
	let groupPickerOpen = $state(false);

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

	const accessOptions = $derived(
		(Object.keys(accessLabels) as UserFieldAccess[]).map((value) => ({
			value,
			label: {
				hidden: m.user_access_hidden_short,
				readonly: m.user_access_readonly_short,
				editable: m.user_access_editable_short
			}[value]()
		}))
	);

	const loadGroups = (search: string, signal?: AbortSignal) =>
		userGroupService
			.list(
				{
					search,
					pagination: { page: 1, limit: 1000 },
					sort: { column: 'friendlyName', direction: 'asc' }
				},
				signal
			)
			.then((res) => res.data);

	const addGroups = async (ids: string[]) => {
		groupAccess = [
			...groupAccess,
			...ids.map((groupId) => ({ groupId, userAccess: 'readonly' as const }))
		];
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
			groupAccess = (field?.groupAccess ?? []).map((o) => ({ ...o }));
			// The names come once per opening, ids of groups that no longer exist stay as they are
			loadGroups('')
				.then(
					(groups) => (groupNames = Object.fromEntries(groups.map((g) => [g.id, g.friendlyName])))
				)
				.catch(axiosErrorToast);
		});
	});

	function submit() {
		if (builtin) {
			onSave({ ...field!, groupAccess });
			open = false;
			return;
		}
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

		// Only what the server accepts for the type is sent
		onSave({
			key: trimmedKey,
			label: label.value.trim(),
			type,
			...(required && type !== 'boolean' && { required: true }),
			userAccess,
			...(type === 'select' && { options: cleanOptions }),
			...(textual(type) && pattern.value.trim() && { pattern: pattern.value.trim() }),
			...(textual(type) && maxLength.value.trim() && { maxLength: Number(maxLength.value) }),
			...(groupAccess.length > 0 && { groupAccess })
		});
		open = false;
	}
</script>

{#snippet GroupRow(group: UserGroupMinimal)}
	<span class="text-control text-fg min-w-0 flex-1 truncate font-medium">{group.friendlyName}</span>
{/snippet}

<Sheet.Root bind:open>
	<Sheet.Content title={builtin ? (field!.label ?? '') : field ? m.edit_field() : m.add_field()}>
		<form id={formId} onsubmit={preventDefault(submit)} class="flex flex-col gap-6">
			{#if !builtin}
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
					<Select.Root type="single" bind:value={userAccess}>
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

				{#if type !== 'boolean'}
					<label class="text-control text-fg flex items-center gap-3">
						<Checkbox bind:checked={required} />
						{m.field_required()}
					</label>
				{/if}
			{/if}

			<Field.Set>
				<Field.Legend variant="label" class="mb-0">{m.group_overrides()}</Field.Legend>
				<Field.Description>{m.group_overrides_helper()}</Field.Description>
				<div class="flex flex-col gap-2">
					{#each groupAccess as override, i (override.groupId)}
						{@const name = groupNames[override.groupId] ?? override.groupId}
						<div class="flex items-center gap-2">
							<span class="text-control text-fg min-w-0 flex-1 truncate">{name}</span>
							<OptionSelect
								value={override.userAccess}
								options={accessOptions}
								aria-label={name}
								onValueChange={(access) => (groupAccess[i].userAccess = access)}
							/>
							<Button
								type="button"
								variant="ghost"
								size="icon-xs"
								aria-label={m.remove_name({ name })}
								onclick={() => (groupAccess = groupAccess.filter((_, j) => j !== i))}
							>
								<XIcon />
							</Button>
						</div>
					{:else}
						<p class="text-control text-fg-muted">{m.no_group_overrides()}</p>
					{/each}
					<div>
						<Button
							type="button"
							variant="ghost"
							size="sm"
							onclick={() => (groupPickerOpen = true)}
						>
							<PlusIcon />
							{m.add_group()}
						</Button>
					</div>
				</div>
			</Field.Set>
		</form>
		{#snippet footer()}
			<Button variant="ghost" onclick={() => (open = false)}>{m.cancel()}</Button>
			<Button type="submit" form={formId}>{field ? m.done() : m.add_field()}</Button>
		{/snippet}
	</Sheet.Content>
</Sheet.Root>

<PickerDialog
	bind:open={groupPickerOpen}
	title={m.add_group()}
	searchLabel={m.search_groups()}
	load={loadGroups}
	exclude={groupAccess.map((o) => o.groupId)}
	row={GroupRow}
	confirmLabel={groupsConfirmLabel}
	onConfirm={addGroups}
/>
