<script lang="ts">
	import AuthHeading from '#lib/components/auth/auth-heading.svelte';
	import AuthTile from '#lib/components/auth/auth-tile.svelte';
	import { authPrimaryClass, authQuietClass } from '#lib/components/auth/auth-util.ts';
	import IdentityRow from '#lib/components/identity-row.svelte';
	import SignInWrapper from '#lib/components/login-wrapper.svelte';
	import { Button } from '@pocket-id/ui/button';
	import { m } from '#lib/paraglide/messages.js';
	import WebAuthnService from '#lib/services/webauthn-service.ts';
	import userStore from '#lib/stores/user-store.js';
	import { clickGuard } from '#lib/utils/click-guard-util.ts';

	const webauthnService = new WebAuthnService();

	let isLoading = $state(false);
	let failed = $state(false);

	async function signOut() {
		isLoading = true;
		failed = false;
		try {
			await webauthnService.logout();
		} catch {
			failed = true;
		}
		isLoading = false;
	}
</script>

<svelte:head>
	<title>{m.sign_out()}</title>
</svelte:head>

<SignInWrapper>
	<AuthTile icon={LogOutIcon} error={failed} />
	<!-- An app that signs someone out without saying where to go next also sends them here -->
	{#if !$userStore}
		<AuthHeading title={m.auth_signed_out()}>
			{m.auth_signed_out_description()}
		</AuthHeading>
		<Button class={authPrimaryClass} href="/login">{m.auth_sign_in_again()}</Button>
	{:else}
		<AuthHeading title={m.auth_sign_out_confirm()}>
			{failed
				? m.auth_sign_out_failed()
				: m.auth_signed_in_as({ name: $userStore.displayName || $userStore.username })}
		</AuthHeading>
		<div class="mb-6">
			<IdentityRow user={$userStore} />
		</div>
		<div class="flex flex-col items-center gap-3">
			<Button {@attach clickGuard} class={authPrimaryClass} {isLoading} onclick={signOut}>
				{failed ? m.try_again() : m.sign_out()}
			</Button>
			<Button variant="link" class={authQuietClass} onclick={() => history.back()}>
				{m.auth_stay_signed_in()}
			</Button>
		</div>
	{/if}
</SignInWrapper>
