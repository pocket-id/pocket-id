<script lang="ts">
	import EnvOverrideLock from '#lib/components/env-override-lock.svelte';
	import OptionSelect from '#lib/components/form/option-select.svelte';
	import SettingsSection from '#lib/components/settings-section.svelte';
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.ts';
	import { Badge } from '@pocket-id/ui/badge';
	import { Button } from '@pocket-id/ui/button';
	import { Switch } from '@pocket-id/ui/switch';
	import { m } from '#lib/paraglide/messages.js';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import type { AllAppConfig } from '#lib/types/application-configuration.type.ts';
	import type { UserField, UserFieldAccess } from '#lib/types/user-field.type.ts';
	import { trackUnsavedValue } from '#lib/utils/unsaved-changes-util.svelte.ts';
	import {
		accessOf,
		accessOptions,
		BUILTIN_KEYS,
		builtinField,
		configuredFields,
		customFields
	} from '#lib/utils/user-field-util.ts';
	import EditIcon from '~icons/solar/pen-bold';
	import PlusIcon from '~icons/solar/add-circle-bold';
	import ArrowDownIcon from '~icons/solar/alt-arrow-down-linear';
	import ArrowUpIcon from '~icons/solar/alt-arrow-up-linear';
	import ChevronRightIcon from '~icons/solar/alt-arrow-right-linear';
	import Trash2Icon from '~icons/solar/trash-bin-minimalistic-bold';
	import UsersGroupIcon from '~icons/solar/users-group-rounded-bold-duotone';
	import UserFieldIcon from '~icons/solar/user-id-bold-duotone';
	import UserFieldSheet from './user-field-sheet.svelte';

	type BuiltinKey = (typeof BUILTIN_KEYS)[number];
	type BuiltinSetting = Required<Pick<UserField, 'required' | 'userAccess' | 'groupAccess'>>;

	let {
		appConfig,
		envOverrides,
		callback
	}: {
		appConfig: AllAppConfig;
		envOverrides: Set<keyof AllAppConfig>;
		callback: (updatedConfig: Partial<AllAppConfig>) => Promise<void>;
	} = $props();

	const toBuiltins = (fields: UserField[]) =>
		Object.fromEntries(
			BUILTIN_KEYS.map((key) => {
				const { required, userAccess, groupAccess } = builtinField(fields, key);
				return [
					key,
					{ required: !!required, userAccess: userAccess!, groupAccess: groupAccess ?? [] }
				];
			})
		) as Record<BuiltinKey, BuiltinSetting>;

	const savedFields = configuredFields(appConfig.userFields);
	let builtins = $state(toBuiltins(savedFields));
	let custom = $state(customFields(savedFields));
	let requireUserEmail = $state(appConfig.requireUserEmail);
	let preferGroupCustomClaims = $state(appConfig.preferGroupCustomClaims);
	let sheetOpen = $state(false);
	let editing = $state<number | null>(null);
	let editingBuiltin = $state<BuiltinKey | null>(null);

	const builtinLabels: Record<BuiltinKey, () => string> = {
		first_name: m.first_name,
		last_name: m.last_name,
		display_name: m.display_name,
		email: m.email
	};
	const options = $derived(accessOptions());
	const accessLabel = (field: UserField) => options.find((o) => o.value === accessOf(field))!.label;
	const typeLabels = $derived({
		text: m.field_type_text(),
		multiline: m.field_type_multiline(),
		boolean: m.field_type_boolean(),
		select: m.field_type_select()
	});

	// Built-ins that equal the defaults are left out, so an untouched configuration stays an empty list
	const serialize = (): UserField[] => [
		...BUILTIN_KEYS.filter(
			(key) =>
				(key !== 'email' && builtins[key].required) ||
				builtins[key].userAccess !== 'editable' ||
				builtins[key].groupAccess.length > 0
		).map((key) => ({
			key,
			...(key !== 'email' && builtins[key].required && { required: true }),
			...(builtins[key].userAccess !== 'editable' && { userAccess: builtins[key].userAccess }),
			...(builtins[key].groupAccess.length > 0 && { groupAccess: builtins[key].groupAccess })
		})),
		...custom
	];

	// Email is required through the setting of the same name, which is saved together with the fields so the server checks them against each other
	trackUnsavedValue(
		() => ({ userFields: serialize(), requireUserEmail, preferGroupCustomClaims }),
		(value) => {
			builtins = toBuiltins(value.userFields);
			custom = customFields(value.userFields);
			requireUserEmail = value.requireUserEmail;
			preferGroupCustomClaims = value.preferGroupCustomClaims;
		},
		callback
	);

	const locked = $derived(envOverrides.has('userFields'));
	const emailLocked = $derived(requireUserEmail || envOverrides.has('requireUserEmail'));

	function setAccess(key: BuiltinKey, userAccess: UserFieldAccess) {
		builtins[key].userAccess = userAccess;
		// A field people can't edit can't be required of them
		if (userAccess !== 'editable') builtins[key].required = false;
	}

	function setRequired(key: BuiltinKey, required: boolean) {
		if (key === 'email') {
			requireUserEmail = required;
			if (required) builtins.email.userAccess = 'editable';
		} else {
			builtins[key].required = required;
		}
	}

	const isRequired = (key: BuiltinKey) =>
		key === 'email' ? requireUserEmail : builtins[key].required;

	function openSheet(index: number | null) {
		editingBuiltin = null;
		editing = index;
		sheetOpen = true;
	}

	function openBuiltinSheet(key: BuiltinKey) {
		editingBuiltin = key;
		sheetOpen = true;
	}

	function saveField(field: UserField) {
		if (editingBuiltin) builtins[editingBuiltin].groupAccess = field.groupAccess ?? [];
		else if (editing === null) custom = [...custom, field];
		else custom[editing] = field;
	}

	function move(index: number, by: -1 | 1) {
		const next = [...custom];
		[next[index], next[index + by]] = [next[index + by], next[index]];
		custom = next;
	}

	function confirmRemove(index: number) {
		const field = custom[index];
		openConfirmDialog({
			title: m.remove_field_question({ name: field.label || field.key }),
			message: m.remove_field_consequence(),
			confirm: {
				label: m.remove_field(),
				destructive: true,
				action: () => (custom = custom.filter((_, i) => i !== index))
			}
		});
	}
</script>

{#snippet lock()}
	{#if locked}<EnvOverrideLock />{/if}
{/snippet}

<fieldset class="flex min-w-0 flex-col gap-8" disabled={$appConfigStore.uiConfigDisabled}>
	<fieldset class="contents" disabled={locked}>
		<SettingsSection
			title={m.built_in_fields()}
			description={m.built_in_fields_description()}
			action={lock}
		>
			<ul class="border-t">
				{#each BUILTIN_KEYS as key (key)}
					{@const name = builtinLabels[key]()}
					<li class="flex min-h-(--row) flex-wrap items-center gap-x-6 gap-y-2 border-b px-4 py-3">
						<label
							for="user-field-access-{key}"
							class="text-control text-fg min-w-40 flex-1 font-medium">{name}</label
						>
						<label class="text-control text-fg flex items-center gap-2">
							<Switch
								checked={isRequired(key)}
								disabled={builtins[key].userAccess !== 'editable' ||
									(key === 'email' && envOverrides.has('requireUserEmail'))}
								aria-label={m.required_switch_for({ name })}
								onCheckedChange={(checked) => setRequired(key, checked)}
							/>
							{m.field_required()}
						</label>
						<OptionSelect
							value={builtins[key].userAccess}
							{options}
							id="user-field-access-{key}"
							disabled={key === 'email' && emailLocked}
							onValueChange={(access) => setAccess(key, access)}
						/>
						{#if builtins[key].groupAccess.length}
							<Badge variant="mono">
								{m.group_overrides_count({ count: builtins[key].groupAccess.length })}
							</Badge>
						{/if}
						<Button
							variant="ghost"
							size="icon-xs"
							aria-label={m.edit_name({ name })}
							onclick={() => openBuiltinSheet(key)}
						>
							<EditIcon />
						</Button>
					</li>
				{/each}
			</ul>
		</SettingsSection>
	</fieldset>

	<fieldset class="contents" disabled={locked}>
		<SettingsSection title={m.custom_fields()} description={m.custom_fields_description()}>
			{#snippet action()}
				{@render lock()}
				<Button variant="secondary" size="sm" onclick={() => openSheet(null)}>
					<PlusIcon />
					{m.add_field()}
				</Button>
			{/snippet}
			<ul class="border-t">
				{#each custom as field, i (field.key)}
					{@const name = field.label || field.key}
					<li class="flex min-h-(--row-2line) items-center border-b ps-4 pe-2">
						<button
							type="button"
							class="hover:bg-fill-row-hover focus-visible:outline-ring flex min-w-0 flex-1 cursor-pointer items-center gap-3 py-2 pe-2 text-start focus-visible:outline-2 focus-visible:-outline-offset-2"
							aria-label={m.edit_name({ name })}
							onclick={() => openSheet(i)}
						>
							<UserFieldIcon class="text-fg-muted size-5 shrink-0" />
							<span class="flex min-w-0 flex-1 flex-col">
								<span class="text-control text-fg truncate font-medium">{name}</span>
								<span class="text-mono-s text-fg-muted truncate font-mono">{field.key}</span>
							</span>
							<span class="flex flex-wrap items-center justify-end gap-1">
								<Badge variant="mono">{typeLabels[field.type ?? 'text']}</Badge>
								{#if field.required}<Badge variant="mono">{m.field_required()}</Badge>{/if}
								{#if field.groupAccess?.length}
									<Badge variant="mono">
										{m.group_overrides_count({ count: field.groupAccess.length })}
									</Badge>
								{/if}
								<span class="text-caption text-fg-muted ps-1">{accessLabel(field)}</span>
							</span>
							<ChevronRightIcon class="text-fg-subtle size-4 shrink-0 rtl:-scale-x-100" />
						</button>
						<Button
							variant="ghost"
							size="icon-xs"
							disabled={i === 0}
							aria-label={m.move_name_up({ name })}
							onclick={() => move(i, -1)}
						>
							<ArrowUpIcon />
						</Button>
						<Button
							variant="ghost"
							size="icon-xs"
							disabled={i === custom.length - 1}
							aria-label={m.move_name_down({ name })}
							onclick={() => move(i, 1)}
						>
							<ArrowDownIcon />
						</Button>
						<Button
							variant="ghost"
							size="icon-xs"
							aria-label={m.remove_name({ name })}
							onclick={() => confirmRemove(i)}
						>
							<Trash2Icon />
						</Button>
					</li>
				{:else}
					<li
						class="text-control text-fg-muted flex min-h-(--row-2line) items-center border-b px-4"
					>
						{m.no_custom_fields_yet()}
					</li>
				{/each}
			</ul>
		</SettingsSection>
	</fieldset>

	<SettingsSection title={m.custom_claims()}>
		<ul class="border-t">
			<li class="flex min-h-(--row-2line) items-center gap-3 border-b px-4 py-2">
				<UsersGroupIcon class="text-fg-muted size-5 shrink-0" />
				<label class="flex min-w-0 flex-1 flex-col" for="prefer-group-custom-claims">
					<span class="text-control text-fg font-medium"
						>{m.config_prefer_group_custom_claims()}</span
					>
					<span class="text-caption text-fg-muted">
						{m.config_prefer_group_custom_claims_description()}
					</span>
				</label>
				{#if envOverrides.has('preferGroupCustomClaims')}<EnvOverrideLock />{/if}
				<Switch
					id="prefer-group-custom-claims"
					bind:checked={preferGroupCustomClaims}
					disabled={envOverrides.has('preferGroupCustomClaims')}
				/>
			</li>
		</ul>
	</SettingsSection>
</fieldset>

<UserFieldSheet
	bind:open={sheetOpen}
	field={editingBuiltin
		? { key: editingBuiltin, label: builtinLabels[editingBuiltin](), ...builtins[editingBuiltin] }
		: editing === null
			? null
			: custom[editing]}
	otherKeys={custom.filter((_, i) => i !== editing).map((f) => f.key)}
	onSave={saveField}
/>
