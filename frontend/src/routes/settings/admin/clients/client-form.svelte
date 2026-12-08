<script lang="ts">
	import AdvancedDisclosure from '#lib/components/advanced-disclosure.svelte';
	import DurationInput from '#lib/components/form/duration-input.svelte';
	import FormInput from '#lib/components/form/form-input.svelte';
	import OptionSelect from '#lib/components/form/option-select.svelte';
	import SearchableSelect from '#lib/components/form/searchable-select.svelte';
	import FormattedMessage from '#lib/components/formatted-message.svelte';
	import SettingRow from '#lib/components/setting-row.svelte';
	import SettingsCard from '#lib/components/settings-card.svelte';
	import { Switch } from '@pocket-id/ui/switch';
	import { Textarea } from '@pocket-id/ui/textarea';
	import { m } from '#lib/paraglide/messages.js';
	import ClaimMappingPolicyService from '#lib/services/claim-mapping-policy-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import type { ClaimMappingPolicyMetadataDto } from '#lib/types/claim-mapping-policy.type.ts';
	import type { Client, ClientCreateWithLogo, ClientLogoPreset } from '#lib/types/oidc.type.ts';
	import { cachedClientLogo } from '#lib/utils/cached-asset-util.ts';
	import { latestRequest } from '#lib/utils/latest-request-util.ts';
	import { debounced } from '#lib/utils/debounce-util.ts';
	import { axiosErrorToast } from '#lib/utils/error-util.ts';
	import { preventDefault } from '#lib/utils/event-util.ts';
	import { createForm } from '#lib/utils/form-util.ts';
	import { trackFormChanges } from '#lib/utils/unsaved-changes-util.svelte.ts';
	import { callbackUrlSchema, optionalUrl } from '#lib/utils/zod-util.ts';
	import ArrowRightIcon from '~icons/solar/arrow-right-linear';
	import { z } from 'zod/v4';
	import { claimsCount, policyHref } from '../claim-mappings/claim-mapping-util';
	import ChangedMarker from './changed-marker.svelte';
	import ClientTypeTiles from './client-type-tiles.svelte';
	import CallbackUrlInput from './callback-url-input.svelte';
	import ClientLogoPicker from './client-logo-picker.svelte';

	let {
		callback,
		existingClient,
		defaultSigningAlgorithm,
		claimMappingPolicies
	}: {
		existingClient: Client;
		// The default key's algorithm, which is the first one discovery lists
		defaultSigningAlgorithm: string;
		// Left out while the claim mappings feature is off, which hides the Claims section
		claimMappingPolicies?: ClaimMappingPolicyMetadataDto[];
		callback: (client: Partial<ClientCreateWithLogo>) => Promise<void>;
	} = $props();

	// What a new client starts with; anything else counts as changed and keeps Advanced open
	const defaultAccessTokenMinutes = 60;
	const defaultRefreshTokenMinutes = 30 * 24 * 60;

	let logo = $state<File | null | undefined>();
	let darkLogo = $state<File | null | undefined>();
	// What discarding restores the previews to; moves forward whenever a logo is saved
	let savedLogoDataURL = existingClient.hasLogo ? cachedClientLogo.getUrl(existingClient.id) : null;
	let savedDarkLogoDataURL = existingClient.hasDarkLogo
		? cachedClientLogo.getUrl(existingClient.id, false)
		: null;
	let logoDataURL: string | null = $state(savedLogoDataURL);
	let darkLogoDataURL: string | null = $state(savedDarkLogoDataURL);
	const isCIMDClient = existingClient.clientType === 'cimd';

	const durationSchema = z
		.number()
		.min(1, { message: m.token_lifetime_minimum() })
		.max(365 * 24 * 60, { message: m.token_lifetime_maximum() })
		.refine((minutes) => Number.isInteger(minutes), {
			message: m.token_lifetime_whole_minutes()
		});

	// A metadata document owns the name and the redirect URIs, so the form shows them as they are and leaves judging them to the server
	const formSchema = z.object({
		name: isCIMDClient ? z.string() : z.string().min(2).max(50),
		notes: z.string().max(5000),
		callbackURLs: z.array(isCIMDClient ? z.string() : callbackUrlSchema).default([]),
		logoutCallbackURLs: z.array(isCIMDClient ? z.string() : callbackUrlSchema).default([]),
		backchannelLogoutURL: z.url().or(z.literal('')),
		isPublic: z.boolean(),
		pkceEnabled: z.boolean(),
		requiresReauthentication: z.boolean(),
		requiresPushedAuthorizationRequests: z.boolean(),
		skipConsent: z.boolean(),
		deviceCodeEnabled: z.boolean(),
		idTokenSignedResponseAlg: z.string(),
		launchURL: optionalUrl,
		logoUrl: optionalUrl,
		darkLogoUrl: optionalUrl,
		accessTokenDurationMinutes: durationSchema,
		refreshTokenDurationMinutes: durationSchema,
		claimMappingPolicyId: z.string()
	});

	type FormSchema = typeof formSchema;
	const formStore = createForm<FormSchema>(formSchema, {
		name: existingClient.name,
		notes: existingClient.notes || '',
		callbackURLs: existingClient.callbackURLs,
		logoutCallbackURLs: existingClient.logoutCallbackURLs,
		backchannelLogoutURL: existingClient.backchannelLogoutURL || '',
		isPublic: existingClient.isPublic,
		pkceEnabled: existingClient.pkceEnabled,
		requiresReauthentication: existingClient.requiresReauthentication,
		requiresPushedAuthorizationRequests: existingClient.requiresPushedAuthorizationRequests,
		skipConsent: existingClient.skipConsent,
		deviceCodeEnabled: existingClient.deviceCodeEnabled,
		idTokenSignedResponseAlg: existingClient.idTokenSignedResponseAlg || '',
		launchURL: existingClient.launchURL || '',
		logoUrl: '',
		darkLogoUrl: '',
		accessTokenDurationMinutes: existingClient.accessTokenDurationMinutes,
		refreshTokenDurationMinutes: existingClient.refreshTokenDurationMinutes,
		claimMappingPolicyId: existingClient.claimMappingPolicyId || ''
	});
	const { inputs } = formStore;

	const changed = $derived({
		logout: $inputs.logoutCallbackURLs.value.length > 0,
		backchannel: !!$inputs.backchannelLogoutURL.value,
		consent: $inputs.skipConsent.value,
		par: $inputs.requiresPushedAuthorizationRequests.value,
		deviceCode: !$inputs.deviceCodeEnabled.value,
		signing: !!$inputs.idTokenSignedResponseAlg.value,
		access: $inputs.accessTokenDurationMinutes.value !== defaultAccessTokenMinutes,
		refresh: $inputs.refreshTokenDurationMinutes.value !== defaultRefreshTokenMinutes,
		claims: !!$inputs.claimMappingPolicyId.value
	});
	const changedCount = $derived(Object.values(changed).filter(Boolean).length);
	const policyService = new ClaimMappingPolicyService();
	const defaultPolicy = claimMappingPolicies?.find((p) => p.isDefault);
	let policyResults = $state(claimMappingPolicies ?? []);
	// Every policy loaded so far, so the selected one keeps its label when a search no longer returns it
	let knownPolicies = $state(claimMappingPolicies ?? []);
	let isPolicySearchLoading = $state(false);
	const latestPolicySearch = latestRequest();
	const onPolicySearch = debounced(
		(search: string) =>
			latestPolicySearch(async (signal) => {
				const result = await policyService.listClaimMappingPolicies(
					{
						search,
						pagination: { page: 1, limit: 20 },
						sort: { column: 'isDefault', direction: 'desc' }
					},
					signal
				);
				policyResults = result.data;
				knownPolicies = [
					...knownPolicies,
					...result.data.filter((p) => !knownPolicies.some((known) => known.id === p.id))
				];
			}),
		300,
		(loading) => (isPolicySearchLoading = loading)
	);
	const selectedPolicy = $derived(
		knownPolicies.find((p) => p.id === $inputs.claimMappingPolicyId.value)
	);
	const policyItems = $derived([
		{ value: '', label: m.default_policy(), description: defaultPolicy?.name ?? '' },
		...[
			...(selectedPolicy && !policyResults.some((p) => p.id === selectedPolicy.id)
				? [selectedPolicy]
				: []),
			...policyResults
		].map((p) => ({ value: p.id, label: p.name, description: claimsCount(p.claimCount) }))
	]);
	// The policy whose claims the client gets, which is the default one while none is selected
	const appliedPolicy = $derived(selectedPolicy ?? defaultPolicy);
	// The algorithms the API accepts for a client, where an empty one follows the default key
	const signingAlgorithmOptions = [
		{
			value: '',
			label: m.default_signing_algorithm({ alg: defaultSigningAlgorithm }),
			description: m.signing_algorithm_default_description()
		},
		{ value: 'RS256', label: 'RS256', description: m.signing_algorithm_rs256_description() },
		{ value: 'PS256', label: 'PS256', description: m.signing_algorithm_ps256_description() },
		{ value: 'ES256', label: 'ES256', description: m.signing_algorithm_es256_description() },
		{ value: 'ES384', label: 'ES384', description: m.signing_algorithm_es384_description() },
		{
			value: 'ML-DSA-65',
			label: 'ML-DSA-65',
			description: m.signing_algorithm_ml_dsa_65_description()
		},
		{
			value: 'ML-DSA-87',
			label: 'ML-DSA-87',
			description: m.signing_algorithm_ml_dsa_87_description()
		}
	];
	const pkceRecommended = $derived(
		existingClient.pkceSupported && !$inputs.isPublic.value && !$inputs.pkceEnabled.value
	);

	async function saveClient(data: z.infer<FormSchema>) {
		await callback({
			...data,
			logo: $inputs.logoUrl?.value ? undefined : logo,
			logoUrl: $inputs.logoUrl?.value,
			darkLogo: $inputs.darkLogoUrl?.value ? undefined : darkLogo,
			darkLogoUrl: $inputs.darkLogoUrl?.value
		});

		const hasLogo = logo != null || !!$inputs.logoUrl?.value;
		const hasDarkLogo = darkLogo != null || !!$inputs.darkLogoUrl?.value;
		if (hasLogo) {
			logoDataURL = cachedClientLogo.getUrl(existingClient.id);
		}
		if (hasDarkLogo) {
			darkLogoDataURL = cachedClientLogo.getUrl(existingClient.id, false);
		}
		savedLogoDataURL = logoDataURL;
		savedDarkLogoDataURL = darkLogoDataURL;
		// The uploaded file has been persisted, so it's no longer "pending" for dirty-tracking
		logo = undefined;
		darkLogo = undefined;
	}

	// Submitting with the Enter key saves right away instead of going through the unsaved-changes bar
	async function onSubmit() {
		const data = formStore.validate();
		if (!data) return;
		await saveClient(data).catch(axiosErrorToast);
	}

	function discardLogoChanges() {
		logo = undefined;
		darkLogo = undefined;
		logoDataURL = savedLogoDataURL;
		darkLogoDataURL = savedDarkLogoDataURL;
	}

	trackFormChanges(() => formStore, saveClient, {
		dirty: () => logo !== undefined || darkLogo !== undefined,
		discard: discardLogoChanges
	});

	function onLogoChange(input: File | string | null, light: boolean = true) {
		if (input == null) return;

		const logoUrlKey = light ? 'logoUrl' : 'darkLogoUrl';

		if (typeof input === 'string') {
			if (light) {
				logo = null;
				logoDataURL = input || null;
			} else {
				darkLogo = null;
				darkLogoDataURL = input || null;
			}
			formStore.setValue(logoUrlKey, input);
		} else {
			if (light) {
				logo = input;
				logoDataURL = URL.createObjectURL(input);
			} else {
				darkLogo = input;
				darkLogoDataURL = URL.createObjectURL(input);
			}
			formStore.setValue(logoUrlKey, '');
		}
	}

	// A preset fills both variants, and clears the dark logo when the icon has no dark variant so a stale one isn't kept
	function selectPreset(preset: ClientLogoPreset) {
		onLogoChange(preset.logoUrl, true);
		if (preset.darkLogoUrl) {
			onLogoChange(preset.darkLogoUrl, false);
		} else {
			resetLogo(false);
		}
	}

	function resetLogo(light: boolean = true) {
		if (light) {
			logo = null;
			logoDataURL = null;
			formStore.setValue('logoUrl', '');
		} else {
			darkLogo = null;
			darkLogoDataURL = null;
			formStore.setValue('darkLogoUrl', '');
		}
	}

	// A public client always uses PKCE, so switching to Public turns it on
	function setPublic(isPublic: boolean) {
		$inputs.isPublic.value = isPublic;
		if (isPublic) $inputs.pkceEnabled.value = true;
	}
</script>

{#snippet callbackUrlDescription()}
	<FormattedMessage
		message={m.callback_url_description}
		links={{ link: 'https://pocket-id.org/docs/advanced/callback-url-wildcards' }}
	/>
{/snippet}

{#snippet switchRow(
	key: 'skipConsent' | 'requiresPushedAuthorizationRequests' | 'deviceCodeEnabled',
	title: string,
	description: string,
	isChanged: boolean,
	defaultValue = false
)}
	<SettingRow
		{title}
		{description}
		changed={isChanged}
		onReset={() => ($inputs[key].value = defaultValue)}
	>
		{#snippet control(props)}
			<Switch {...props} bind:checked={$inputs[key].value} />
		{/snippet}
	</SettingRow>
{/snippet}

<form onsubmit={preventDefault(onSubmit)} class="flex flex-col gap-4">
	<SettingsCard title={m.application()}>
		<div class="@container flex flex-col gap-6 py-4">
			<ClientLogoPicker
				clientName={$inputs.name.value}
				{logoDataURL}
				{darkLogoDataURL}
				iconLibrary={$appConfigStore.iconLibrary}
				{onLogoChange}
				onPresetSelect={selectPreset}
				onReset={() => {
					resetLogo(true);
					resetLogo(false);
				}}
			/>
			<div class="grid gap-6 @3xl:grid-cols-2">
				<FormInput
					label={m.name()}
					description={isCIMDClient ? m.set_by_the_metadata_document() : undefined}
					readonly={isCIMDClient}
					bind:input={$inputs.name}
				/>
				<FormInput
					label={m.launch_url()}
					optional
					description={m.opened_when_someone_launches_name_from_my_apps()}
					placeholder="https://"
					type="url"
					inputClass="font-mono"
					bind:input={$inputs.launchURL}
				/>
			</div>
			<ClientTypeTiles
				bind:isPublic={() => $inputs.isPublic.value, setPublic}
				disabled={isCIMDClient}
			/>
		</div>
	</SettingsCard>

	<SettingsCard title={m.redirects()}>
		<div class="py-4">
			<CallbackUrlInput
				label={m.callback_urls()}
				description={callbackUrlDescription}
				placeholder="https://app.example.com/auth/callback"
				emptyText={m.no_callback_urls()}
				testIdPrefix="callback-url"
				readonly={isCIMDClient}
				bind:urls={$inputs.callbackURLs.value}
				error={$inputs.callbackURLs.error}
			/>
		</div>
	</SettingsCard>

	<SettingsCard title={m.security()}>
		<div>
			<SettingRow
				title={m.pkce()}
				description={m.pkce_row_description()}
				consequence={$inputs.isPublic.value
					? m.public_clients_always_use_pkce()
					: pkceRecommended
						? m.name_supports_pkce({ name: existingClient.name })
						: undefined}
			>
				{#snippet control(props)}
					<Switch
						{...props}
						disabled={isCIMDClient || $inputs.isPublic.value}
						bind:checked={$inputs.pkceEnabled.value}
					/>
				{/snippet}
			</SettingRow>
			<SettingRow
				title={m.requires_reauthentication()}
				description={m.requires_reauthentication_row_description()}
			>
				{#snippet control(props)}
					<Switch {...props} bind:checked={$inputs.requiresReauthentication.value} />
				{/snippet}
			</SettingRow>
		</div>
	</SettingsCard>

	<SettingsCard title={m.notes()}>
		<div class="py-4">
			<FormInput description={m.client_notes_description()} input={$inputs.notes}>
				<Textarea
					aria-label={m.notes()}
					rows={4}
					placeholder={m.client_notes_placeholder()}
					aria-invalid={!!$inputs.notes.error}
					bind:value={$inputs.notes.value}
				/>
			</FormInput>
		</div>
	</SettingsCard>

	<AdvancedDisclosure summary={m.client_advanced_summary()} {changedCount}>
		<SettingsCard title={m.sign_out_section()}>
			<div class="flex flex-col gap-6 py-4">
				<CallbackUrlInput
					label={m.logout_callback_urls()}
					description={callbackUrlDescription}
					placeholder="https://app.example.com/logout"
					emptyText={m.no_logout_callback_urls()}
					testIdPrefix="logout-callback-url"
					readonly={isCIMDClient}
					changed={changed.logout}
					onReset={isCIMDClient ? undefined : () => ($inputs.logoutCallbackURLs.value = [])}
					bind:urls={$inputs.logoutCallbackURLs.value}
					error={$inputs.logoutCallbackURLs.error}
				/>
				<div class="relative min-w-0">
					<FormInput
						label={m.backchannel_logout_url()}
						optional
						description={m.backchannel_logout_url_helper()}
						type="url"
						inputClass="font-mono"
						readonly={isCIMDClient}
						changed={changed.backchannel}
						bind:input={$inputs.backchannelLogoutURL}
					/>
					{#if changed.backchannel && !isCIMDClient}
						<ChangedMarker
							label={m.backchannel_logout_url()}
							onReset={() => ($inputs.backchannelLogoutURL.value = '')}
						/>
					{/if}
				</div>
			</div>
		</SettingsCard>

		<SettingsCard title={m.authorization()}>
			<div>
				{@render switchRow(
					'skipConsent',
					m.skip_consent(),
					m.skip_consent_row_description({ name: existingClient.name }),
					changed.consent
				)}
				{@render switchRow(
					'requiresPushedAuthorizationRequests',
					m.requires_pushed_authorization_requests(),
					m.requires_pushed_authorization_requests_description(),
					changed.par
				)}
				{@render switchRow(
					'deviceCodeEnabled',
					m.device_code_enabled(),
					m.device_code_enabled_description(),
					changed.deviceCode,
					true
				)}
			</div>
		</SettingsCard>

		<SettingsCard title={m.tokens()}>
			<div>
				<div class="grid gap-6 border-b py-4 sm:grid-cols-2">
					<div class="relative min-w-0">
						<DurationInput
							id="access-token-lifetime"
							label={m.access_token_lifetime()}
							changed={changed.access}
							bind:input={$inputs.accessTokenDurationMinutes}
						/>
						{#if changed.access}
							<ChangedMarker
								label={m.access_token_lifetime()}
								onReset={() =>
									($inputs.accessTokenDurationMinutes.value = defaultAccessTokenMinutes)}
							/>
						{/if}
					</div>
					<div class="relative min-w-0">
						<DurationInput
							id="refresh-token-lifetime"
							label={m.refresh_token_inactivity_timeout()}
							description={m.refresh_token_lifetime_helper({
								name: existingClient.name,
								appName: $appConfigStore.appName
							})}
							changed={changed.refresh}
							bind:input={$inputs.refreshTokenDurationMinutes}
						/>
						{#if changed.refresh}
							<ChangedMarker
								label={m.refresh_token_inactivity_timeout()}
								onReset={() =>
									($inputs.refreshTokenDurationMinutes.value = defaultRefreshTokenMinutes)}
							/>
						{/if}
					</div>
				</div>
				<SettingRow
					title={m.signing_algorithm()}
					description={m.signing_algorithm_description({ name: existingClient.name })}
					consequence={$inputs.idTokenSignedResponseAlg.value.startsWith('ML-DSA')
						? m.signing_algorithm_ml_dsa_consequence()
						: undefined}
					changed={changed.signing}
					onReset={() => ($inputs.idTokenSignedResponseAlg.value = '')}
				>
					{#snippet control(props)}
						<OptionSelect
							{...props}
							options={signingAlgorithmOptions}
							value={$inputs.idTokenSignedResponseAlg.value}
							onValueChange={(alg) => ($inputs.idTokenSignedResponseAlg.value = alg)}
						/>
					{/snippet}
				</SettingRow>
			</div>
		</SettingsCard>

		{#if claimMappingPolicies}
			<SettingsCard title={m.claims()}>
				<div class="flex flex-col gap-3 py-4">
					<div class="relative max-w-100 min-w-0">
						<FormInput
							label={m.claim_mapping_policy()}
							description={m.claim_mapping_policy_helper()}
							labelFor="claim-mapping-policy"
							changed={changed.claims}
							input={$inputs.claimMappingPolicyId}
						>
							<SearchableSelect
								id="claim-mapping-policy"
								items={policyItems}
								bind:value={$inputs.claimMappingPolicyId.value}
								isLoading={isPolicySearchLoading}
								oninput={(e) => onPolicySearch(e.currentTarget.value)}
							/>
						</FormInput>
						{#if changed.claims}
							<ChangedMarker
								label={m.claim_mapping_policy()}
								onReset={() => ($inputs.claimMappingPolicyId.value = '')}
							/>
						{/if}
					</div>
					{#if appliedPolicy}
						<a
							href={policyHref(appliedPolicy.id)}
							class="text-control text-fg focus-visible:outline-ring inline-flex w-fit items-center gap-1 rounded-xs font-medium hover:underline focus-visible:outline-2 focus-visible:outline-offset-2"
						>
							{m.see_the_claims_in_name({ name: appliedPolicy.name })}
							<ArrowRightIcon class="size-3.5 rtl:-scale-x-100" />
						</a>
					{/if}
				</div>
			</SettingsCard>
		{/if}
	</AdvancedDisclosure>
</form>
