<script lang="ts">
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.ts';
	import DocsLink from '#lib/components/docs-link.svelte';
	import FormInput from '#lib/components/form/form-input.svelte';
	import SettingRow from '#lib/components/setting-row.svelte';
	import SettingsCard from '#lib/components/settings-card.svelte';
	import { Badge } from '@pocket-id/ui/badge';
	import { Button } from '@pocket-id/ui/button';
	import { Switch } from '@pocket-id/ui/switch';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import ScimService from '#lib/services/scim-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import type { Client } from '#lib/types/oidc.type.ts';
	import type { ScimServiceProvider, ScimServiceProviderCreate } from '#lib/types/scim.type.ts';
	import { axiosErrorToast } from '#lib/utils/error-util.ts';
	import { preventDefault } from '#lib/utils/event-util.ts';
	import { createForm } from '#lib/utils/form-util.ts';
	import { trackFormChanges } from '#lib/utils/unsaved-changes-util.svelte.ts';
	import BanIcon from '~icons/solar/forbidden-circle-bold';
	import RefreshCwIcon from '~icons/solar/refresh-bold';
	import ShieldOffIcon from '~icons/solar/shield-cross-bold-duotone';
	import GroupsIcon from '~icons/solar/users-group-two-rounded-bold-duotone';
	import { toast } from 'svelte-sonner';
	import { z } from 'zod/v4';

	let {
		client,
		existingProvider,
		onSave,
		onDisable
	}: {
		client: Client;
		existingProvider?: ScimServiceProvider;
		onSave: (provider: ScimServiceProviderCreate) => Promise<void>;
		onDisable: () => Promise<void>;
	} = $props();

	const scimService = new ScimService();

	let isSyncing = $state(false);
	let lastSyncedAt = $state(existingProvider?.lastSyncedAt);

	const formSchema = z.object({
		endpoint: z.url(),
		token: z.string().optional(),
		skipCertVerify: z.boolean(),
		skipGroups: z.boolean()
	});
	type FormSchema = typeof formSchema;

	const formStore = createForm<FormSchema>(formSchema, {
		endpoint: existingProvider?.endpoint || '',
		// The saved token is never sent to the browser, so undefined leaves it out of the request to keep it, while an empty string removes it
		token: existingProvider?.hasToken ? undefined : '',
		skipCertVerify: existingProvider?.skipCertVerify ?? false,
		skipGroups: existingProvider?.skipGroups ?? false
	});
	const { inputs } = formStore;

	// A disabled provider keeps its configuration, so its fields can still be changed without enabling it
	const isEnabled = $derived(!!existingProvider && !existingProvider.disabled);

	async function saveProvider(
		data: z.infer<FormSchema>,
		disabled = existingProvider?.disabled ?? false
	) {
		await onSave({ ...data, clientId: client.id, disabled });
	}

	// Enable, disable and sync have their own buttons rather than going through the unsaved-changes bar, so they report their outcome themselves
	async function trySaveProvider(disabled?: boolean) {
		const data = formStore.validate();
		if (!data) return false;
		try {
			await saveProvider(data, disabled);
			formStore.commit(data);
			return true;
		} catch (e) {
			axiosErrorToast(e);
			return false;
		}
	}

	// Enabling also saves pending changes, like enabling LDAP does
	async function onEnable() {
		if (await trySaveProvider(false)) toast.success(m.provisioning_enabled());
	}

	// Tracked by the unsaved-changes bar once the provider exists; until then Enable provisioning saves it
	trackFormChanges(() => formStore, saveProvider, { enabled: () => !!existingProvider });

	function confirmDisable() {
		openConfirmDialog({
			title: m.disable_provisioning_question(),
			message: m.disable_provisioning_consequence({
				appName: $appConfigStore.appName,
				name: client.name
			}),
			confirm: {
				label: m.disable_provisioning(),
				destructive: true,
				icon: BanIcon,
				action: async () => {
					try {
						await onDisable();
						toast.success(m.provisioning_disabled());
					} catch (e) {
						axiosErrorToast(e);
					}
				}
			}
		});
	}

	function onSync() {
		if (!formStore.isDirty()) return syncProvider();
		openConfirmDialog({
			title: m.save_changes_question(),
			message: m.scim_save_changes_description(),
			confirm: {
				label: m.save_and_sync(),
				action: async () => {
					if (await trySaveProvider()) syncProvider();
				}
			}
		});
	}

	async function syncProvider() {
		isSyncing = true;
		try {
			await scimService.syncServiceProvider(existingProvider!.id);
			lastSyncedAt = new Date().toISOString();
			toast.success(m.name_synced({ name: client.name }));
		} catch {
			toast.error(m.scim_sync_failed());
		} finally {
			isSyncing = false;
		}
	}
</script>

<SettingsCard title={m.scim_provisioning()}>
	{#snippet description()}
		{m.scim_section_description({ appName: $appConfigStore.appName, name: client.name })}
		<DocsLink href="https://pocket-id.org/docs/configuration/scim" />
	{/snippet}
	<form onsubmit={preventDefault(onEnable)}>
		<div
			class="flex min-h-13 flex-wrap items-center gap-x-4 gap-y-3 py-3 shadow-[inset_0_-1px_0_var(--border)]"
		>
			<div class="flex min-w-0 flex-1 basis-64 flex-col gap-0.5" role="status">
				{#if !isEnabled}
					<Badge variant="muted">{m.off()}</Badge>
				{:else if lastSyncedAt}
					<Badge variant="success">
						{m.synced_date({
							date: new Date(lastSyncedAt).toLocaleString(getLocale(), {
								dateStyle: 'medium',
								timeStyle: 'short'
							})
						})}
					</Badge>
				{:else}
					<Badge variant="muted">{m.never_synced()}</Badge>
				{/if}
			</div>
			<div class="flex flex-wrap items-center gap-2">
				{#if isEnabled}
					<Button variant="secondary" size="sm" isLoading={isSyncing} onclick={onSync}>
						<RefreshCwIcon />
						{m.sync_now()}
					</Button>
					<Button variant="ghost" size="sm" onclick={confirmDisable}>
						{m.disable_provisioning_ellipsis()}
					</Button>
				{:else}
					<Button type="submit" size="sm">{m.enable_provisioning()}</Button>
				{/if}
			</div>
		</div>
		<div class="flex flex-col gap-4 py-4 shadow-[inset_0_-1px_0_var(--border)]">
			<FormInput
				label={m.scim_endpoint()}
				placeholder="https://scim.example.com/v2"
				inputClass="font-mono"
				bind:input={$inputs.endpoint}
			/>
			<FormInput
				label={m.scim_token()}
				optional
				type="password"
				placeholder={
					$inputs.token?.value === undefined ? m.scim_token_saved_placeholder() : undefined
				}
				inputClass="font-mono"
				bind:input={$inputs.token}
			/>
		</div>
		<SettingRow title={m.sync_groups()} description={m.sync_groups_description()} icon={GroupsIcon}>
			{#snippet control(props)}
				<Switch
					{...props}
					bind:checked={() => !$inputs.skipGroups.value, (v) => ($inputs.skipGroups.value = !v)}
				/>
			{/snippet}
		</SettingRow>
		<SettingRow
			title={m.skip_certificate_verification()}
			description={m.config_self_signed_only()}
			icon={ShieldOffIcon}
		>
			{#snippet control(props)}
				<Switch {...props} bind:checked={$inputs.skipCertVerify.value} />
			{/snippet}
		</SettingRow>
	</form>
</SettingsCard>
