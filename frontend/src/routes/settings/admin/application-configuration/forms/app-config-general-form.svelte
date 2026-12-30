<script lang="ts">
	import FormInput from '#lib/components/form/form-input.svelte';
	import SettingRow from '#lib/components/setting-row.svelte';
	import SettingsCard from '#lib/components/settings-card.svelte';
	import { Button } from '@pocket-id/ui/button';
	import { Switch } from '@pocket-id/ui/switch';
	import { page } from '$app/state';
	import { m } from '#lib/paraglide/messages.js';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import type { AllAppConfig } from '#lib/types/application-configuration.type.ts';
	import type { PasskeyMigration } from '#lib/types/passkey.type.ts';
	import { createForm, pickSchemaValues } from '#lib/utils/form-util.ts';
	import { trackFormChanges } from '#lib/utils/unsaved-changes-util.svelte.ts';
	import GlobeIcon from '~icons/solar/global-bold-duotone';
	import HouseIcon from '~icons/solar/home-2-bold-duotone';
	import UserPenIcon from '~icons/solar/pen-new-square-bold-duotone';
	import { z } from 'zod/v4';
	import OptionSelect from '#lib/components/form/option-select.svelte';

	let {
		callback,
		appConfig,
		envOverrides,
		migration
	}: {
		appConfig: AllAppConfig;
		envOverrides: Set<keyof AllAppConfig>;
		migration: PasskeyMigration;
		callback: (appConfig: Partial<AllAppConfig>) => Promise<void>;
	} = $props();

	const homePageUrlOptions = [
		{ label: m.my_account(), value: '/settings/account' },
		{ label: m.my_apps(), value: '/settings/apps' }
	];

	const formSchema = z.object({
		appName: z.string().min(2).max(30),
		homePageUrl: z.string(),
		allowOwnAccountEdit: z.boolean()
	});

	const formStore = createForm(formSchema, pickSchemaValues(formSchema, appConfig));
	const inputs = formStore.inputs;

	trackFormChanges(() => formStore, callback);
</script>

<fieldset class="flex min-w-0 flex-col gap-4" disabled={$appConfigStore.uiConfigDisabled}>
	<SettingsCard title={m.application()}>
		<div class="py-4 shadow-[inset_0_-1px_0_var(--border)]">
			<FormInput
				class="max-w-[400px]"
				label={m.application_name()}
				envOverride={envOverrides.has('appName')}
				bind:input={$inputs.appName}
			/>
		</div>
		<SettingRow
			title={m.config_address()}
			description={
				migration.previousDomain
					? m.config_address_moving({
							domain: page.url.host,
							previousDomain: migration.previousDomain
						})
					: page.url.host
			}
			icon={GlobeIcon}
		>
			{#snippet control({ 'aria-describedby': describedBy })}
				<Button
					variant="secondary"
					size="sm"
					href="/settings/admin/application-configuration/domain-move"
					aria-describedby={describedBy}
				>
					{migration.previousDomain || migration.outdatedPasskeys > 0
						? m.config_address_continue_move()
						: m.domain_move_title()}
				</Button>
			{/snippet}
		</SettingRow>
		<SettingRow
			title={m.app_config_home_page()}
			description={m.config_home_page_description()}
			icon={HouseIcon}
			envOverride={envOverrides.has('homePageUrl')}
		>
			{#snippet control(props)}
				<OptionSelect
					{...props}
					value={$inputs.homePageUrl.value}
					options={homePageUrlOptions}
					onValueChange={(v) => ($inputs.homePageUrl.value = v)}
				/>
			{/snippet}
		</SettingRow>
		<SettingRow
			title={m.config_self_account_editing()}
			description={m.config_self_account_editing_description()}
			icon={UserPenIcon}
			envOverride={envOverrides.has('allowOwnAccountEdit')}
		>
			{#snippet control(props)}
				<Switch {...props} bind:checked={$inputs.allowOwnAccountEdit.value} />
			{/snippet}
		</SettingRow>
	</SettingsCard>
</fieldset>
