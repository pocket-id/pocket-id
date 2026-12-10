<script lang="ts">
	import EnvOverrideLock from '#lib/components/env-override-lock.svelte';
	import CustomClaimsInput from '#lib/components/form/custom-claims-input.svelte';
	import UserGroupInput from '#lib/components/form/user-group-input.svelte';
	import SettingsCard from '#lib/components/settings-card.svelte';
	import * as Field from '@pocket-id/ui/field';
	import * as RadioGroup from '@pocket-id/ui/radio-group';
	import { m } from '#lib/paraglide/messages.js';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import type { AllAppConfig } from '#lib/types/application-configuration.type.ts';
	import { trackUnsavedValue } from '#lib/utils/unsaved-changes-util.svelte.ts';
	import InfoIcon from '~icons/solar/info-circle-bold-duotone';

	let {
		appConfig,
		envOverrides,
		showCustomClaims,
		callback
	}: {
		appConfig: AllAppConfig;
		envOverrides: Set<keyof AllAppConfig>;
		showCustomClaims: boolean;
		callback: (updatedConfig: Partial<AllAppConfig>) => Promise<void>;
	} = $props();

	let selectedGroupIds = $state<string[]>(appConfig.signupDefaultUserGroupIDs ?? []);
	let customClaims = $state(appConfig.signupDefaultCustomClaims ?? []);
	let allowUserSignups = $state(appConfig.allowUserSignups);

	const appName = $derived($appConfigStore.appName);
	const signupOptions = $derived([
		{
			value: 'disabled',
			label: m.config_signup_disabled(),
			description: m.config_signup_disabled_description()
		},
		{
			value: 'withToken',
			label: m.config_signup_with_token(),
			description: m.config_signup_with_token_description()
		},
		{
			value: 'open',
			label: m.config_signup_open(),
			description: m.config_signup_open_description({ appName })
		}
	]);

	trackUnsavedValue(
		() => ({
			allowUserSignups,
			signupDefaultUserGroupIDs: selectedGroupIds,
			signupDefaultCustomClaims: customClaims
		}),
		(value) => {
			allowUserSignups = value.allowUserSignups;
			selectedGroupIds = value.signupDefaultUserGroupIDs;
			customClaims = value.signupDefaultCustomClaims;
		},
		callback
	);
</script>

<fieldset class="flex min-w-0 flex-col gap-4" disabled={$appConfigStore.uiConfigDisabled}>
	<SettingsCard
		title={m.config_who_can_sign_up()}
		envOverride={envOverrides.has('allowUserSignups')}
	>
		<fieldset class="flex flex-col gap-3 py-4" disabled={envOverrides.has('allowUserSignups')}>
			<RadioGroup.Root
				bind:value={
					() => allowUserSignups, (v) => (allowUserSignups = v as AllAppConfig['allowUserSignups'])
				}
				aria-label={m.config_who_can_sign_up()}
				class="gap-2"
			>
				{#each signupOptions as option (option.value)}
					<Field.Label for="signup-{option.value}">
						<Field.Field orientation="horizontal" class="items-start">
							<RadioGroup.Item id="signup-{option.value}" value={option.value} class="mt-0.5" />
							<Field.Content>
								<Field.Title>{option.label}</Field.Title>
								<Field.Description>{option.description}</Field.Description>
							</Field.Content>
						</Field.Field>
					</Field.Label>
				{/each}
			</RadioGroup.Root>
			{#if allowUserSignups === 'withToken'}
				<p class="text-caption text-fg-muted flex items-start gap-1.5" aria-live="polite">
					<InfoIcon class="mt-[3px] size-3 shrink-0" />
					<a href="/settings/admin/users" class="inline-link">{m.config_manage_signup_tokens()}</a>
				</p>
			{/if}
		</fieldset>
	</SettingsCard>

	<SettingsCard title={m.config_new_accounts()}>
		<div class="flex flex-col gap-6 py-4">
			<fieldset class="contents" disabled={envOverrides.has('signupDefaultUserGroupIDs')}>
				<Field.Field class="max-w-[400px]">
					<div class="flex items-center gap-2">
						<Field.Label for="default-groups">{m.config_default_groups()}</Field.Label>
						{#if envOverrides.has('signupDefaultUserGroupIDs')}
							<EnvOverrideLock />
						{/if}
					</div>
					<UserGroupInput bind:selectedGroupIds />
					<Field.Description>{m.config_default_groups_description()}</Field.Description>
				</Field.Field>
			</fieldset>
			{#if showCustomClaims}
				<fieldset class="contents" disabled={envOverrides.has('signupDefaultCustomClaims')}>
					<Field.Field>
						<div class="flex items-center gap-2">
							<Field.Label>{m.config_default_custom_claims()}</Field.Label>
							{#if envOverrides.has('signupDefaultCustomClaims')}
								<EnvOverrideLock />
							{/if}
						</div>
						<CustomClaimsInput bind:customClaims />
					</Field.Field>
				</fieldset>
			{/if}
		</div>
	</SettingsCard>
</fieldset>
