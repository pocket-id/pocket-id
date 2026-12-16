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
	import WebAuthnService from '#lib/services/webauthn-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import userStore from '#lib/stores/user-store.ts';
	import { getWebauthnErrorMessage } from '#lib/utils/error-util.ts';
	import { getsLoginCodes } from '#lib/utils/login-code-util.ts';
	import { cssMs } from '#lib/utils/style.ts';
	import { goto } from '$app/navigation';
	import SkipForwardIcon from '~icons/solar/skip-next-bold';
	import { fade } from 'svelte/transition';

	let { data } = $props();

	const webauthnService = new WebAuthnService();

	let isLoading = $state(false);
	let success = $state(false);
	let failure: { message: string; closed: boolean } | undefined = $state();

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
		if (getsLoginCodes($userStore, data.preferences, $appConfigStore)) {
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
	<AuthTile {success} error={!!failure} />
	<AuthHeading title={success ? m.auth_passkey_added() : m.auth_add_a_passkey()}>
		{#if success}
			{m.auth_taking_you_to_your_account()}
		{:else if failure}
			{failure.closed ? m.auth_passkey_prompt_closed() : failure.message}
		{:else}
			{m.auth_add_passkey_description()}
		{/if}
	</AuthHeading>
	{#if !success}
		<div class="flex flex-col items-center gap-3" out:fade={{ duration: cssMs('--dur-fast') }}>
			<Button class={authPrimaryClass} onclick={createPasskeyAndContinue} {isLoading}>
				{failure ? m.try_again() : m.add_passkey()}
			</Button>
			<Button variant="link" class={authQuietClass} onclick={skipForNow} disabled={isLoading}>
				{m.skip_for_now()}
			</Button>
		</div>
	{/if}
</SignInWrapper>
