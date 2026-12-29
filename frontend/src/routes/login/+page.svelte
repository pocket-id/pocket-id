<script lang="ts">
	import AuthHeading from '#lib/components/auth/auth-heading.svelte';
	import AuthTile from '#lib/components/auth/auth-tile.svelte';
	import {
		alternativeSignInHref,
		authPrimaryClass,
		authQuietClass,
		focusPrimary,
		goToRedirect,
		isPasskeyPromptClosed,
		successHold,
		takingYouMessage
	} from '#lib/components/auth/auth-util.ts';
	import { appearance } from '#lib/components/appearance/appearance.svelte.ts';
	import SignInWrapper from '#lib/components/login-wrapper.svelte';
	import { Button } from '@pocket-id/ui/button';
	import { m } from '#lib/paraglide/messages.js';
	import WebAuthnService from '#lib/services/webauthn-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import { keepSignedIn } from '#lib/stores/keep-signed-in-store.svelte.ts';
	import userStore from '#lib/stores/user-store.ts';
	import { getWebauthnErrorMessage } from '#lib/utils/error-util.ts';
	import { cssMs } from '#lib/utils/style.ts';
	import { browserSupportsWebAuthn, startAuthentication } from '@simplewebauthn/browser';
	import { fade } from 'svelte/transition';
	import PasskeyIcon from '~icons/solar/key-minimalistic-bold-duotone';

	let { data } = $props();

	const webauthnService = new WebAuthnService();

	let isLoading = $state(false);
	let success = $state(false);
	let failure: { message: string; closed: boolean } | undefined = $state();

	const canSignUp = $derived($appConfigStore.allowUserSignups === 'open');

	// A browser without WebAuthn can never finish a passkey sign-in, so the page points to the other ways right away
	const passkeysSupported = browserSupportsWebAuthn();

	async function authenticate() {
		failure = undefined;
		isLoading = true;
		try {
			const loginOptions = await webauthnService.getLoginOptions();
			const authResponse = await startAuthentication({ optionsJSON: loginOptions });
			const user = await webauthnService.finishLogin(authResponse);

			await keepSignedIn.ask();
			await userStore.setUser(user);
			success = true;
			await successHold();
			await goToRedirect(data.redirect);
		} catch (e) {
			failure = { message: getWebauthnErrorMessage(e), closed: isPasskeyPromptClosed(e) };
		}
		isLoading = false;
	}
</script>

<svelte:head>
	<title>{m.sign_in()}</title>
</svelte:head>

<SignInWrapper>
	<AuthTile icon={PasskeyIcon} {success} warning={!passkeysSupported} error={!!failure} />
	<AuthHeading
		title={success
			? m.auth_signed_in()
			: m.sign_in_to_appname({ appName: $appConfigStore.appName })}
	>
		{#if success}
			{takingYouMessage(data.redirect)}
		{:else if !passkeysSupported}
			{m.auth_passkeys_not_supported()}
		{:else if failure}
			{failure.closed ? m.auth_passkey_prompt_closed() : failure.message}
		{:else if canSignUp && appearance.saved.signInLayout !== 'widget'}
			{@render signUpLink()}
		{:else}
			{m.auth_confirm_its_you_to_continue()}
		{/if}
	</AuthHeading>
	{#if !success}
		<div class="flex flex-col items-center gap-3" out:fade={{ duration: cssMs('--dur-fast') }}>
			{#if passkeysSupported}
				<Button {@attach focusPrimary} class={authPrimaryClass} {isLoading} onclick={authenticate}>
					{failure ? m.try_again() : m.auth_sign_in_with_passkey()}
				</Button>
				<Button variant="link" class={authQuietClass} href={alternativeSignInHref()}>
					{m.auth_other_ways_to_sign_in()}
				</Button>
			{:else}
				<Button {@attach focusPrimary} class={authPrimaryClass} href={alternativeSignInHref()}>
					{m.auth_other_ways_to_sign_in()}
				</Button>
			{/if}
		</div>
		<!-- The login widget offers signing up below its links instead of in the subtitle -->
		{#if canSignUp && appearance.saved.signInLayout === 'widget'}
			<p
				class="text-body text-fg-muted border-border mt-4 border-t pt-5 text-center"
				out:fade={{ duration: cssMs('--dur-fast') }}
			>
				{@render signUpLink()}
			</p>
		{/if}
	{/if}
</SignInWrapper>

{#snippet signUpLink()}
	{m.auth_new_here()}
	<a href="/signup" class="inline-link in-data-login-widget:text-(--widget-link)">
		{m.auth_create_an_account()}
	</a>
{/snippet}
