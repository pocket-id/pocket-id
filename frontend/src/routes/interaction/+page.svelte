<script lang="ts">
	import { refreshAll } from '$app/navigation';
	import ActionPanel from '#lib/components/auth/action-panel.svelte';
	import AuthHeading from '#lib/components/auth/auth-heading.svelte';
	import {
		alternativeSignInHref,
		authPrimaryClass,
		authQuietClass,
		focusPrimary,
		isPasskeyPromptClosed,
		mayLackPasskey
	} from '#lib/components/auth/auth-util.ts';
	import OtherPasskeyDomainButton from '#lib/components/auth/other-passkey-domain-button.svelte';
	import AuthorizeTiles from '#lib/components/auth/authorize-tiles.svelte';
	import TrustLine from '#lib/components/auth/trust-line.svelte';
	import IdentityRow from '#lib/components/identity-row.svelte';
	import SignInWrapper from '#lib/components/login-wrapper.svelte';
	import ScopeList from '#lib/components/scope-list.svelte';
	import { Button } from '@pocket-id/ui/button';
	import { Spinner } from '@pocket-id/ui/spinner';
	import { m } from '#lib/paraglide/messages.js';
	import OidcService from '#lib/services/oidc-service.ts';
	import WebAuthnService from '#lib/services/webauthn-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import { keepSignedIn } from '#lib/stores/keep-signed-in-store.svelte.ts';
	import { passkeyMove } from '#lib/stores/passkey-move-store.svelte.ts';
	import userStore from '#lib/stores/user-store.ts';
	import type { InteractionStep } from '#lib/types/oidc.type.ts';
	import { clickGuard } from '#lib/utils/click-guard-util.ts';
	import { getClientIDHost } from '#lib/utils/client-id-util.ts';
	import { getAxiosErrorCode, getWebauthnErrorMessage } from '#lib/utils/error-util.ts';
	import { cssMs } from '#lib/utils/style.ts';
	import { browserSupportsWebAuthn } from '@simplewebauthn/browser';
	import { onMount } from 'svelte';
	import ChevronRightIcon from '~icons/solar/alt-arrow-right-linear';
	import type { PageProps } from './$types';

	const webauthnService = new WebAuthnService();
	const oidcService = new OidcService();

	let { data }: PageProps = $props();
	let interactionSession = $state(data.interactionSession);
	let isLoading = $state(false);
	// Signing in keeps the sign-in step on screen until the next step is known, so the card changes size once
	let signingIn = $state(false);
	let redirectUrl: string | undefined = $state();
	let showFallback = $state(false);
	// Scopes granted on this page stay in view while the browser leaves, so the wide card does not collapse into a small one
	let granted = $state(false);
	let failure:
		| { message: string; code?: string; closed: boolean; mayLackPasskey: boolean }
		| undefined = $state();
	let currentStep = $derived(interactionSession.currentStep);
	// Every requested scope starts selected so the user only has to deselect the ones they do not want to grant
	let selectedScopes = $state([...(data.interactionSession.scopes ?? [])]);

	const client = $derived(interactionSession.client);
	// Metadata-document clients go by their host in body copy, because their display name is self-declared
	const clientName = $derived(getClientIDHost(client) ?? client.name);
	// openid shows nothing, so a request for only openid and no API keeps the compact card
	const hasScopes = $derived(
		!!interactionSession.api || (interactionSession.scopes ?? []).some((s) => s !== 'openid')
	);
	const emailVerificationRequired = $derived(failure?.code === 'email_verification_required');
	const view = $derived(
		redirectUrl
			? 'success'
			: !$userStore || signingIn
				? 'sign-in'
				: emailVerificationRequired
					? 'verify'
					: failure?.code === 'oidc_access_denied'
						? 'denied'
						: (currentStep ?? 'authenticate')
	);
	// A browser without WebAuthn can never finish a passkey sign-in, so the sign-in step points to the other ways right away
	const passkeysUnsupported = $derived(view === 'sign-in' && !browserSupportsWebAuthn());
	const showScopes = $derived(hasScopes && (view === 'consent' || (view === 'success' && granted)));

	// Someone who signed in another way, like with a login code, comes back here already signed in, so the sign-in step continues without a second click
	onMount(() => {
		if ($userStore && currentStep === 'authenticate') handlePipeline();
	});

	// Without a signed-in user the page goes back to the sign-in step, which continues the same request
	async function useDifferentAccount() {
		await webauthnService.logout();
		failure = undefined;
	}

	async function handlePipeline(otherDomain = false) {
		isLoading = true;
		signingIn = !$userStore;
		failure = undefined;
		try {
			if (!$userStore) {
				await authenticate(otherDomain);
				// The browser remembers by now which passkey worked, so the next prompt asks for that one
				otherDomain = false;

				// Signing in is not consent, so an interaction that already waits at the consent step shows it first
				if (currentStep === 'consent') return;
			}

			if (currentStep === 'reauthenticate') {
				await reauthenticate(otherDomain);
			}

			await completeInteraction(currentStep!);
		} catch (e) {
			failure = {
				message: getWebauthnErrorMessage(e),
				code: getAxiosErrorCode(e),
				closed: isPasskeyPromptClosed(e),
				mayLackPasskey: mayLackPasskey(e)
			};
		} finally {
			isLoading = false;
			signingIn = false;
		}
	}

	async function authenticate(otherDomain: boolean) {
		const authResponse = await webauthnService.requestPasskey(otherDomain);
		const user = await webauthnService.finishLogin(authResponse);
		await passkeyMove.ask(user.outdatedPasskeyId);
		await keepSignedIn.ask();
		await userStore.setUser(user);
		await refreshAll();
	}

	async function reauthenticate(otherDomain: boolean) {
		try {
			await webauthnService.reauthenticate();
		} catch {
			const authResponse = await webauthnService.requestPasskey(otherDomain);
			await webauthnService.reauthenticate(authResponse);
		}
	}

	async function completeInteraction(step: InteractionStep) {
		const result = await oidcService.completeAuthorizeInteractionStep(
			interactionSession.id,
			step,
			step === 'consent' ? selectedScopes : undefined
		);
		if (result.interaction) {
			// A step that is still required did not count, because another account has signed in since this page loaded
			// The page still shows the previous account, so it starts over for the new one
			if (result.interaction.requiredSteps.includes(step)) {
				window.location.reload();
				return;
			}

			interactionSession = result.interaction;
			// The scopes on offer can change with the interaction, so a selection made for the previous one never carries over
			selectedScopes = [...(result.interaction.scopes ?? [])];
			if (interactionSession.currentStep == 'reauthenticate') {
				await handlePipeline();
			}
			return;
		}

		if (result.redirectUrl) {
			granted = step === 'consent';
			redirectUrl = result.redirectUrl;
			// A slow client keeps this page on screen, so a hint follows after a few seconds
			// It is no link to the redirect URL, because that works only once and following it again would cancel the sign-in that is still loading
			setTimeout(() => (showFallback = true), cssMs('--t-redirect-fallback'));
		}
	}

	// The redirect waits for the tiles to settle, because a fast client would otherwise replace the check before it is seen
	function redirect() {
		setTimeout(() => (window.location.href = redirectUrl!), cssMs('--t-success-dwell'));
	}
</script>

<svelte:head>
	<title>{m.sign_in_to({ name: clientName })}</title>
</svelte:head>

<SignInWrapper wide={showScopes} done={view === 'success'}>
	<AuthorizeTiles
		{client}
		success={!!redirectUrl}
		warning={passkeysUnsupported}
		error={!!failure}
		onsuccessshown={redirect}
	/>

	{#if view === 'success'}
		<AuthHeading title={m.auth_signed_in()}>
			{m.auth_taking_you_to({ name: clientName })}
		</AuthHeading>
		<p
			class={[
				'text-body text-fg-muted wrap-anywhere transition-opacity duration-(--dur-base)',
				{ invisible: !showFallback, 'opacity-0': !showFallback }
			]}
		>
			{m.auth_redirect_taking_long({ name: clientName })}
		</p>
	{:else}
		<AuthHeading
			title={
				view === 'select_account'
					? m.auth_choose_an_account()
					: view === 'reauthenticate'
						? m.auth_confirm_its_you()
						: view === 'consent'
							? m.auth_allow_access()
							: m.auth_sign_in_to_client({ name: clientName })
			}
		>
			{#if passkeysUnsupported}
				{m.auth_passkeys_not_supported()}
			{:else if failure}
				{failure.closed ? m.auth_passkey_prompt_closed() : failure.message}
			{:else if view === 'select_account'}
				{m.auth_continue_with_chosen_account({ name: clientName })}
			{:else if view === 'reauthenticate'}
				{m.auth_confirm_with_passkey({ name: clientName })}
			{:else if view === 'consent'}
				{m.auth_client_wants_your_account({ name: clientName })}
			{:else}
				{m.auth_sign_in_to_client_question({
					name: clientName,
					appName: $appConfigStore.appName
				})}
			{/if}
		</AuthHeading>

		{#if view === 'consent' || view === 'authenticate'}
			<TrustLine {client} />
		{/if}

		{#if view === 'select_account'}
			<div class="mb-6" data-testid="account-selection">
				<button
					type="button"
					class="group/account focus-visible:outline-ring after:bg-fg/4 transition-motion relative block w-full rounded-md text-start after:pointer-events-none after:absolute after:inset-0 after:rounded-[inherit] after:opacity-0 after:transition-opacity after:duration-(--dur-fast) hover:after:opacity-100 focus-visible:outline-2 focus-visible:outline-offset-2 active:scale-(--press-scale)"
					aria-busy={isLoading || undefined}
					disabled={isLoading}
					onclick={() => handlePipeline()}
					{@attach focusPrimary}
					{@attach clickGuard}
				>
					<IdentityRow user={$userStore!}>
						<span class="text-fg-muted shrink-0">
							{#if isLoading}
								<Spinner class="size-4" />
							{:else}
								<ChevronRightIcon
									class="size-4 transition-transform duration-(--dur-fast) group-hover/account:translate-x-(--nudge) rtl:-scale-x-100 rtl:group-hover/account:-translate-x-(--nudge)"
								/>
							{/if}
						</span>
					</IdentityRow>
				</button>
			</div>
		{:else if $userStore && view !== 'verify' && view !== 'sign-in'}
			<div class="mb-6">
				<IdentityRow user={$userStore} />
			</div>
		{/if}
	{/if}

	{#snippet side()}
		{#if showScopes && view === 'success'}
			<!-- The granted scopes only fill the second column, because stacked under the outcome they would read as another question -->
			<div class="max-lg:hidden">
				<ScopeList
					scopes={selectedScopes}
					scopeInfo={interactionSession.scopeInfo ?? []}
					api={interactionSession.api}
				/>
			</div>
		{:else if showScopes}
			<div class="mb-6">
				<ScopeList
					scopes={interactionSession.scopes || []}
					scopeInfo={interactionSession.scopeInfo ?? []}
					api={interactionSession.api}
					bind:selectedScopes
				/>
			</div>
		{/if}
	{/snippet}

	{#snippet actions()}
		{#if view !== 'success'}
			<ActionPanel>
				<!-- Steps that share a button remount it, so each new step takes focus -->
				{#key view}
					<div class="flex flex-col items-center gap-3">
						{#if view === 'verify'}
							<Button {@attach focusPrimary} class={authPrimaryClass} href="/settings/account">
								{m.verify_email_address()}
							</Button>
						{:else if passkeysUnsupported}
							<Button
								{@attach focusPrimary}
								class={authPrimaryClass}
								href={alternativeSignInHref()}
							>
								{m.auth_other_ways_to_sign_in()}
							</Button>
						{:else if view === 'sign-in'}
							<Button
								{@attach focusPrimary}
								class={authPrimaryClass}
								{isLoading}
								onclick={() => handlePipeline()}
							>
								{failure ? m.try_again() : m.auth_sign_in_with_passkey()}
							</Button>
							<Button variant="link" class={authQuietClass} href={alternativeSignInHref()}>
								{m.auth_other_ways_to_sign_in()}
							</Button>
						{:else if view === 'denied'}
							<Button {@attach focusPrimary} class={authPrimaryClass} onclick={useDifferentAccount}>
								{m.use_a_different_account()}
							</Button>
						{:else if view === 'select_account'}
							<Button variant="link" class={authQuietClass} onclick={useDifferentAccount}>
								{m.use_a_different_account()}
							</Button>
						{:else}
							<!-- A metadata-document client goes by its host, which can be longer than the button -->
							<Button
								{@attach focusPrimary}
								{@attach clickGuard}
								class={authPrimaryClass}
								{isLoading}
								onclick={() => handlePipeline()}
							>
								<span class="truncate">
									{failure
										? m.try_again()
										: view === 'reauthenticate'
											? m.auth_continue_with_passkey()
											: m.auth_continue_to({ name: clientName })}
								</span>
							</Button>
						{/if}
						{#if failure?.mayLackPasskey}
							<OtherPasskeyDomainButton disabled={isLoading} onclick={() => handlePipeline(true)} />
						{/if}
						<!-- Cancel goes back through authorize, so the app hears access_denied instead of the person being left on Pocket ID -->
						<!-- Signing in asks nothing of the person yet, so that step leaves it out -->
						{#if view !== 'sign-in'}
							<Button
								variant="link"
								class={authQuietClass}
								href={`/authorize?interaction=${encodeURIComponent(interactionSession.id)}&cancel=true`}
							>
								{view === 'consent' ? m.auth_dont_allow() : m.cancel()}
							</Button>
						{/if}
					</div>
				{/key}
			</ActionPanel>
		{/if}
	{/snippet}
</SignInWrapper>
