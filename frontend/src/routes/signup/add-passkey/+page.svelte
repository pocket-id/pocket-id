<script lang="ts">
	import AuthHeading from '#lib/components/auth/auth-heading.svelte';
	import AuthTile from '#lib/components/auth/auth-tile.svelte';
	import {
		authPrimaryClass,
		authQuietClass,
		isPasskeyPromptClosed,
		successHold
	} from '#lib/components/auth/auth-util.ts';
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.ts';
	import SignInWrapper from '#lib/components/login-wrapper.svelte';
	import { Button } from '@pocket-id/ui/button';
	import { m } from '#lib/paraglide/messages.js';
	import UserService from '#lib/services/user-service.ts';
	import WebAuthnService from '#lib/services/webauthn-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import userStore from '#lib/stores/user-store.ts';
	import { axiosErrorToast, getWebauthnErrorMessage } from '#lib/utils/error-util.ts';
	import { getsLoginCodes } from '#lib/utils/login-code-util.ts';
	import { cssMs } from '#lib/utils/style.ts';
	import { goto } from '$app/navigation';
	import { browserSupportsWebAuthn } from '@simplewebauthn/browser';
	import SkipForwardIcon from '~icons/solar/skip-next-bold';
	import { toast } from 'svelte-sonner';
	import { fade } from 'svelte/transition';
	import PasskeyIcon from '~icons/solar/key-minimalistic-bold-duotone';

	let { data } = $props();

	const webauthnService = new WebAuthnService();
	const userService = new UserService();

	let isLoading = $state(false);
	let success = $state(false);
	let failure: { message: string; closed: boolean } | undefined = $state();

	const passkeysSupported = browserSupportsWebAuthn();
	const getsCodes = $derived(getsLoginCodes($userStore, data.preferences, $appConfigStore));
	// Login codes only reach a confirmed address, so confirming it is the way back in for someone who can't add a passkey here
	const confirmEmail = $derived(
		!passkeysSupported &&
			!getsCodes &&
			!!$userStore &&
			getsLoginCodes({ ...$userStore, emailUnconfirmed: false }, data.preferences, $appConfigStore)
	);

	const skipOnly = $derived(!passkeysSupported && !confirmEmail);

	async function createPasskeyAndContinue() {
		isLoading = true;
		failure = undefined;
		try {
			await webauthnService.createCredential();
			dismiss();
			success = true;
			await successHold();
			await goto('/settings/account');
		} catch (e) {
			failure = { message: getWebauthnErrorMessage(e), closed: isPasskeyPromptClosed(e) };
		}
		isLoading = false;
	}

	// Skipping leaves the person without a way back in once the session ends, so it asks once, unless they get login codes by email
	function skipForNow() {
		if (getsCodes) {
			skip();
			return;
		}
		openConfirmDialog({
			title: m.auth_skip_passkey_title(),
			message: m.auth_skip_passkey_description(),
			confirm: {
				label: m.skip_for_now(),
				destructive: true,
				icon: SkipForwardIcon,
				action: skip
			}
		});
	}

	async function sendConfirmationEmail() {
		isLoading = true;
		try {
			await userService.sendEmailVerification();
			toast.success(m.email_verification_sent());
			skip();
		} catch (e) {
			axiosErrorToast(e);
		}
		isLoading = false;
	}

	function skip() {
		dismiss();
		goto('/settings/account');
	}

	function dismiss() {
		const inOneDay = Date.now() + 24 * 60 * 60 * 1000;
		localStorage.setItem('skip-passkey-setup-until', inOneDay.toString());
	}
</script>

<svelte:head>
	<title>{m.auth_add_a_passkey()}</title>
</svelte:head>

<SignInWrapper>
	<AuthTile icon={PasskeyIcon} {success} warning={skipOnly} error={!!failure} />
	<AuthHeading
		title={success
			? m.auth_passkey_added()
			: confirmEmail
				? m.auth_confirm_your_email()
				: m.auth_add_a_passkey()}
	>
		{#if success}
			{m.auth_taking_you_to_your_account()}
		{:else if confirmEmail}
			{m.auth_confirm_your_email_description({ email: $userStore!.email! })}
		{:else if !passkeysSupported}
			{m.auth_add_passkey_not_supported({ appName: $appConfigStore.appName })}
		{:else if failure}
			{failure.closed ? m.auth_passkey_prompt_closed() : failure.message}
		{:else}
			{m.auth_add_passkey_description()}
		{/if}
	</AuthHeading>
	{#if !success}
		<div class="flex flex-col items-center gap-3" out:fade={{ duration: cssMs('--dur-fast') }}>
			{#if confirmEmail}
				<Button class={authPrimaryClass} onclick={sendConfirmationEmail} {isLoading}>
					{m.send_email()}
				</Button>
			{:else if passkeysSupported}
				<Button class={authPrimaryClass} onclick={createPasskeyAndContinue} {isLoading}>
					{failure ? m.try_again() : m.add_passkey()}
				</Button>
			{/if}
			<!-- Without a passkey or an email to confirm, skipping is the only way forward -->
			<Button
				variant={skipOnly ? 'secondary' : 'link'}
				class={skipOnly ? authPrimaryClass : authQuietClass}
				onclick={skipForNow}
				disabled={isLoading}
			>
				{m.skip_for_now()}
			</Button>
		</div>
	{/if}
</SignInWrapper>
