<script lang="ts">
	import ActionPanel from '#lib/components/auth/action-panel.svelte';
	import AuthHeading from '#lib/components/auth/auth-heading.svelte';
	import AuthTile from '#lib/components/auth/auth-tile.svelte';
	import { authPrimaryClass } from '#lib/components/auth/auth-util.ts';
	import SignInWrapper from '#lib/components/login-wrapper.svelte';
	import SettingRow from '#lib/components/setting-row.svelte';
	import SettingsCard from '#lib/components/settings-card.svelte';
	import { Button } from '@pocket-id/ui/button';
	import { Switch } from '@pocket-id/ui/switch';
	import { m } from '#lib/paraglide/messages.js';
	import AppConfigService from '#lib/services/app-config-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import type { Feature } from '#lib/types/feature.type.ts';
	import { axiosErrorToast } from '#lib/utils/error-util.ts';
	import { featureSections } from '#lib/utils/feature-util.ts';
	import { goto } from '$app/navigation';

	let { data } = $props();

	const appConfigService = new AppConfigService();
	const sections = $derived(featureSections($appConfigStore.appName));

	let enabled = $state(
		Object.fromEntries(
			Object.entries(data.features).map(([id, feature]) => [id, feature.enabled])
		) as Record<Feature, boolean>
	);
	let isLoading = $state(false);

	// Continuing goes through the settings, which ask for a passkey next
	async function save() {
		isLoading = true;
		try {
			await appConfigService.update({
				enabledFeatures: (Object.keys(enabled) as Feature[]).filter((id) => enabled[id])
			});
			await goto('/settings');
		} catch (e) {
			axiosErrorToast(e);
			isLoading = false;
		}
	}
</script>

<svelte:head>
	<title>{m.welcome_question()}</title>
</svelte:head>

<SignInWrapper wide sheetWidth="760px">
	<AuthTile />
	<AuthHeading title={m.welcome_question()}>{m.welcome_description()}</AuthHeading>

	{#snippet side()}
		<div class="mb-6 flex flex-col gap-4">
			{#each sections as section (section.title)}
				<SettingsCard title={section.title}>
					{#each section.rows as row (row.id)}
						<SettingRow title={row.title} description={row.description} icon={row.icon}>
							{#snippet control(props)}
								<Switch {...props} bind:checked={enabled[row.id]} />
							{/snippet}
						</SettingRow>
					{/each}
				</SettingsCard>
			{/each}
		</div>
	{/snippet}

	{#snippet actions()}
		<ActionPanel>
			<div class="flex flex-col items-center gap-3">
				<Button class={authPrimaryClass} {isLoading} onclick={save}>
					{m.auth_continue()}
				</Button>
				<p class="text-control text-fg-muted text-center">{m.welcome_change_later()}</p>
			</div>
		</ActionPanel>
	{/snippet}
</SignInWrapper>
