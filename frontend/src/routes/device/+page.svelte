<script lang="ts">
	import ActionPanel from '#lib/components/auth/action-panel.svelte';
	import AuthHeading from '#lib/components/auth/auth-heading.svelte';
	import AuthTile from '#lib/components/auth/auth-tile.svelte';
	import {
		alternativeSignInHref,
		authPrimaryClass,
		authQuietClass,
		isPasskeyPromptClosed,
		mayLackPasskey
	} from '#lib/components/auth/auth-util.ts';
	import OtherPasskeyDomainButton from '#lib/components/auth/other-passkey-domain-button.svelte';
	import AuthorizeTiles from '#lib/components/auth/authorize-tiles.svelte';
	import CodeGroup from '#lib/components/auth/code-group.svelte';
	import CodeLine from '#lib/components/auth/code-line.svelte';
	import TrustLine from '#lib/components/auth/trust-line.svelte';
	import IdentityRow from '#lib/components/identity-row.svelte';
	import SignInWrapper from '#lib/components/login-wrapper.svelte';
	import ScopeList from '#lib/components/scope-list.svelte';
	import { Button } from '@pocket-id/ui/button';
	import { Label } from '@pocket-id/ui/label';
	import { m } from '#lib/paraglide/messages.js';
	import DeviceLoginService from '#lib/services/device-login-service.ts';
	import OIDCService from '#lib/services/oidc-service.ts';
	import WebAuthnService from '#lib/services/webauthn-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import { keepSignedIn } from '#lib/stores/keep-signed-in-store.svelte.ts';
	import { passkeyMove } from '#lib/stores/passkey-move-store.svelte.ts';
	import userStore from '#lib/stores/user-store.ts';
	import type { DeviceLoginVerificationInfo } from '#lib/types/device-login.type.ts';
	import type { OidcDeviceCodeInfo } from '#lib/types/oidc.type.ts';
	import { clickGuard } from '#lib/utils/click-guard-util.ts';
	import { getClientIDHost } from '#lib/utils/client-id-util.ts';
	import { getAxiosErrorCode, getWebauthnErrorMessage } from '#lib/utils/error-util.ts';
	import { preventDefault } from '#lib/utils/event-util.ts';
	import { onMount, untrack } from 'svelte';

	let { data } = $props();

	const deviceLoginService = new DeviceLoginService();
	const oidcService = new OIDCService();
	const webauthnService = new WebAuthnService();

	let userCode = $state(data.code || '');
	let isLoading = $state(false);
	let deviceInfo: OidcDeviceCodeInfo | undefined = $state();
	let deviceLoginInfo: DeviceLoginVerificationInfo | undefined = $state();
	let success = $state(false);
	let deviceLoginOutcome: 'approved' | 'denied' | undefined = $state();
	let deviceLoginDecision: 'approve' | 'deny' | undefined = $state();
	let failure:
		| { message: string; code?: string; closed: boolean; mayLackPasskey: boolean }
		| undefined = $state();
	let selectedScopes: string[] = $state([]);
	let reauthenticated = $state(false);
	let normalizedUserCode = $derived(
		userCode.trim().toUpperCase().replaceAll('I', '1').replaceAll('O', '0')
	);
	let codeComplete = $derived(normalizedUserCode.length === 8);
	let deviceLoginLocation = $derived(
		deviceLoginInfo?.city && deviceLoginInfo.country
			? `${deviceLoginInfo.city}, ${deviceLoginInfo.country}`
			: deviceLoginInfo?.city || deviceLoginInfo?.country || m.unknown()
	);

	const client = $derived(deviceInfo?.client);
	const clientName = $derived(client ? (getClientIDHost(client) ?? client.name) : '');
	const view = $derived(
		deviceLoginOutcome
			? deviceLoginOutcome
			: success
				? 'authorized'
				: deviceLoginInfo
					? 'review'
					: client
						? 'consent'
						: 'enter'
	);
	// Failures of the code itself show under the cells, everything else in the status line
	const codeFailure = $derived(
		view === 'enter' &&
			(failure?.code === 'oidc_device_code_expired'
				? 'expired'
				: failure?.code === 'oidc_invalid_device_code' || failure?.code === 'device_login_expired'
					? 'invalid'
					: undefined)
	);
	const statusFailure = $derived(codeFailure ? undefined : failure);
	// Granted scopes stay in view after approving, so the wide card does not collapse into a small one
	const showScopes = $derived(view === 'consent' || view === 'authorized');

	// Typing again clears the last outcome
	$effect(() => {
		void userCode;
		untrack(() => (failure = undefined));
	});

	onMount(() => {
		// Device login codes always show a confirmation before approval
		if (data.code && normalizedUserCode.startsWith('P') && $userStore) {
			authorize();
		}
	});

	async function authorize(otherDomain = false) {
		if (!codeComplete) return;
		if (codeFailure === 'expired') {
			userCode = '';
			return;
		}

		isLoading = true;
		failure = undefined;
		try {
			await authenticateUserIfNeeded(otherDomain);

			let isDeviceLoginCode = normalizedUserCode.startsWith('P');
			if (isDeviceLoginCode) {
				deviceLoginInfo = await deviceLoginService.inspectRequest(normalizedUserCode);
				return;
			}

			// The consent screen is always shown, even for a client the user approved before, because anyone may have started the device request
			if (!deviceInfo) {
				deviceInfo = await oidcService.getDeviceCodeInfo(normalizedUserCode);
				// Every requested scope starts selected so the user only has to deselect the ones they do not want to grant
				selectedScopes = [...(deviceInfo.scope ?? [])];
				return;
			}

			if (deviceInfo.reauthenticationRequired && !reauthenticated) {
				await reauthenticate(otherDomain);
				reauthenticated = true;
			}

			await oidcService.verifyDeviceCode(normalizedUserCode, selectedScopes);
			success = true;
		} catch (error) {
			setFailure(error);
		} finally {
			isLoading = false;
		}
	}

	async function authenticateUserIfNeeded(otherDomain: boolean) {
		if ($userStore) return;

		const authResponse = await webauthnService.requestPasskey(otherDomain);
		const user = await webauthnService.finishLogin(authResponse);
		await passkeyMove.ask(user.outdatedPasskeyId);
		await keepSignedIn.ask();
		await userStore.setUser(user);
	}

	// The code stays valid when an account is refused, so the page goes back to it and loads what the next account may grant
	async function useDifferentAccount() {
		await webauthnService.logout();
		deviceInfo = undefined;
		reauthenticated = false;
		failure = undefined;
	}

	async function decideDeviceLogin(decision: 'approve' | 'deny', otherDomain = false) {
		isLoading = true;
		deviceLoginDecision = decision;
		failure = undefined;
		try {
			if (decision === 'approve') {
				await reauthenticate(otherDomain);
			}
			await deviceLoginService.decideRequest(normalizedUserCode, decision);
			deviceLoginOutcome = decision === 'approve' ? 'approved' : 'denied';
		} catch (error) {
			setFailure(error);
		} finally {
			isLoading = false;
			deviceLoginDecision = undefined;
		}
	}

	async function reauthenticate(otherDomain: boolean) {
		try {
			await webauthnService.reauthenticate();
		} catch {
			const authResponse = await webauthnService.requestPasskey(otherDomain);
			await webauthnService.reauthenticate(authResponse);
		}
	}

	function setFailure(error: unknown) {
		failure = {
			message: getWebauthnErrorMessage(error),
			code: getAxiosErrorCode(error),
			closed: isPasskeyPromptClosed(error),
			mayLackPasskey: mayLackPasskey(error)
		};
	}
</script>

<svelte:head>
	<title>{m.auth_connect_a_device()}</title>
</svelte:head>

{#snippet status(fallback: string)}
	{#if statusFailure}
		{statusFailure.closed ? m.auth_passkey_prompt_closed() : statusFailure.message}
	{:else}
		{fallback}
	{/if}
{/snippet}

<SignInWrapper wide={showScopes} done={view === 'authorized'}>
	{#if client && (view === 'consent' || view === 'authorized')}
		<AuthorizeTiles {client} success={view === 'authorized'} error={!!statusFailure} />
	{:else}
		<AuthTile success={view === 'approved'} error={!!statusFailure} />
	{/if}

	{#if view === 'authorized'}
		<AuthHeading title={m.auth_device_connected()}>
			{m.auth_device_authorized_description({ name: clientName })}
		</AuthHeading>
	{:else if view === 'approved'}
		<AuthHeading title={m.auth_signed_in()}>{m.auth_close_this_tab()}</AuthHeading>
	{:else if view === 'denied'}
		<AuthHeading title={m.auth_denied()}>{m.auth_close_this_tab()}</AuthHeading>
	{:else if view === 'review'}
		<AuthHeading title={m.auth_approve_sign_in()}>
			{@render status(m.auth_check_code_matches_other_device())}
		</AuthHeading>
		<div
			class="mb-4 flex items-center font-mono text-xl font-medium"
			data-testid="device-login-code"
		>
			{#each
				[deviceLoginInfo!.userCode.slice(0, 4), deviceLoginInfo!.userCode.slice(4)] as group, i (i)
			}
				{#if i > 0}
					<span class="text-fg-muted w-7 shrink-0 text-center text-xs">–</span>
				{/if}
				<span class="bg-surface-sunken flex min-w-0 flex-1 rounded-sm">
					{#each group as char, j (j)}
						<span class="grid h-13 min-w-0 flex-1 place-items-center max-sm:h-11">{char}</span>
					{/each}
				</span>
			{/each}
		</div>
		<dl class="mb-6 flex flex-col gap-1.5">
			<div class="grid grid-cols-[100px_minmax(0,1fr)] items-baseline gap-2">
				<dt class="text-caption text-fg-muted">{m.device()}</dt>
				<!-- The other device chooses this text, so it stays on one line and out of the instructions -->
				<dd class="text-control truncate">{deviceLoginInfo!.device || m.unknown()}</dd>
			</div>
			<div class="grid grid-cols-[100px_minmax(0,1fr)] items-baseline gap-2">
				<dt class="text-caption text-fg-muted">{m.auth_location()}</dt>
				<dd class="text-control">{deviceLoginLocation}</dd>
			</div>
			<div class="grid grid-cols-[100px_minmax(0,1fr)] items-baseline gap-2">
				<dt class="text-caption text-fg-muted">{m.auth_ip_address()}</dt>
				<dd class="text-mono-s font-mono">{deviceLoginInfo!.ipAddress || m.unknown()}</dd>
			</div>
		</dl>
		<div class="mb-6">
			<IdentityRow user={$userStore!} />
		</div>
		<!-- Refusing a security request is an answer, so Deny is a full-width button rather than a text action -->
		<ActionPanel>
			<div class="flex flex-col gap-3">
				<Button
					{@attach clickGuard}
					class={authPrimaryClass}
					disabled={isLoading}
					isLoading={deviceLoginDecision === 'approve'}
					onclick={() => decideDeviceLogin('approve')}
				>
					{statusFailure ? m.try_again() : m.approve()}
				</Button>
				{#if failure?.mayLackPasskey}
					<OtherPasskeyDomainButton
						disabled={isLoading}
						onclick={() => decideDeviceLogin('approve', true)}
					/>
				{/if}
				<Button
					variant="secondary"
					class={authPrimaryClass}
					disabled={isLoading}
					isLoading={deviceLoginDecision === 'deny'}
					onclick={() => decideDeviceLogin('deny')}
				>
					{m.deny()}
				</Button>
			</div>
		</ActionPanel>
	{:else if view === 'consent' && client}
		<AuthHeading title={m.auth_sign_in_to_client({ name: clientName })}>
			{@render status(
				m.auth_device_sign_in_to_client_question({
					name: clientName,
					appName: $appConfigStore.appName
				})
			)}
		</AuthHeading>
		<TrustLine {client} />
		{#if $userStore}
			<div class="mb-6">
				<IdentityRow user={$userStore} />
			</div>
		{/if}
	{:else}
		<AuthHeading title={m.auth_connect_a_device()}>
			{@render status(
				codeFailure === 'expired'
					? m.auth_device_code_expired_description()
					: m.auth_enter_device_code()
			)}
		</AuthHeading>
		<form onsubmit={preventDefault(() => authorize())} class="flex flex-col">
			<Label for="device-code" class="mb-2">{m.auth_device_code()}</Label>
			<CodeGroup
				id="device-code"
				groups={[4, 4]}
				uppercase
				bind:value={userCode}
				invalid={!!codeFailure}
				readonly={isLoading || codeFailure === 'expired'}
				aria-describedby="device-code-line"
				autofocus={!userCode}
			/>
			<CodeLine id="device-code-line" tone={codeFailure ? 'error' : undefined}>
				{#if codeFailure === 'invalid'}
					{m.auth_code_did_not_work()}
				{:else if codeFailure === 'expired'}
					{m.auth_code_has_expired()}
				{/if}
			</CodeLine>
			<div class="mt-6 flex flex-col items-center gap-3">
				<Button type="submit" class={authPrimaryClass} disabled={!codeComplete} {isLoading}>
					{codeFailure === 'expired' ? m.auth_enter_a_new_code() : m.auth_continue()}
				</Button>
				{#if !$userStore}
					{#if failure?.mayLackPasskey}
						<OtherPasskeyDomainButton disabled={isLoading} onclick={() => authorize(true)} />
					{/if}
					<Button variant="link" class={authQuietClass} href={alternativeSignInHref()}>
						{m.auth_other_ways_to_sign_in()}
					</Button>
				{/if}
				<Button variant="link" class={authQuietClass} href="/">{m.cancel()}</Button>
			</div>
		</form>
	{/if}

	{#snippet side()}
		{#if view === 'authorized'}
			<!-- The granted scopes only fill the second column, because stacked under the outcome they would read as another question -->
			<div class="max-lg:hidden">
				<ScopeList
					scopes={selectedScopes}
					scopeInfo={deviceInfo!.scopeInfo || []}
					api={deviceInfo!.api}
				/>
			</div>
		{:else if view === 'consent' && client}
			<div class="mb-6">
				<ScopeList
					scopes={deviceInfo!.scope || []}
					scopeInfo={deviceInfo!.scopeInfo || []}
					api={deviceInfo!.api}
					bind:selectedScopes
				/>
			</div>
		{/if}
	{/snippet}

	{#snippet actions()}
		{#if view === 'consent' && client}
			<ActionPanel>
				<div class="flex flex-col items-center gap-3">
					{#if failure?.code === 'email_verification_required'}
						<Button class={authPrimaryClass} href="/settings/account">
							{m.verify_email_address()}
						</Button>
					{:else if failure?.code === 'oidc_access_denied'}
						<Button class={authPrimaryClass} onclick={useDifferentAccount}>
							{m.use_a_different_account()}
						</Button>
					{:else}
						<Button
							{@attach clickGuard}
							class={authPrimaryClass}
							{isLoading}
							onclick={() => authorize()}
						>
							{statusFailure ? m.try_again() : m.approve()}
						</Button>
						{#if failure?.mayLackPasskey}
							<OtherPasskeyDomainButton disabled={isLoading} onclick={() => authorize(true)} />
						{/if}
					{/if}
					<Button variant="link" class={authQuietClass} href="/">{m.cancel()}</Button>
				</div>
			</ActionPanel>
		{/if}
	{/snippet}
</SignInWrapper>
