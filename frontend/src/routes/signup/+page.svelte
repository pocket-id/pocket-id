<script lang="ts">
	import AuthHeading from '#lib/components/auth/auth-heading.svelte';
	import AuthTile from '#lib/components/auth/auth-tile.svelte';
	import { authPrimaryClass, authQuietClass } from '#lib/components/auth/auth-util.ts';
	import SignInWrapper from '#lib/components/login-wrapper.svelte';
	import SignupForm from '#lib/components/signup/signup-form.svelte';
	import { Button } from '@pocket-id/ui/button';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import UserService from '#lib/services/user-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import userStore from '#lib/stores/user-store.ts';
	import type { UserSignUp } from '#lib/types/user.type.ts';
	import { getAxiosErrorMessage } from '#lib/utils/error-util.ts';
	import { tryCatch } from '#lib/utils/try-catch-util.ts';
	import { goto } from '$app/navigation';
	import { browserSupportsWebAuthn } from '@simplewebauthn/browser';

	let { data } = $props();
	const userService = new UserService();

	const mode = $appConfigStore.allowUserSignups;
	const closed = !data.token && mode !== 'open';
	// Without WebAuthn the new user could never add a passkey and would be locked out of the account
	const passkeysSupported = browserSupportsWebAuthn();

	let error: string | undefined = $state();

	async function handleSignup(userData: UserSignUp) {
		error = undefined;
		const result = await tryCatch(
			userService.signup({ ...userData, locale: getLocale(), token: data.token })
		);

		if (result.error) {
			error = getAxiosErrorMessage(result.error);
			return;
		}

		await userStore.setUser(result.data);
		await goto('/');
	}
</script>

<svelte:head>
	<title>{m.signup()}</title>
</svelte:head>

<SignInWrapper>
	<AuthTile error={!!error || (!closed && !passkeysSupported)} />
	{#if closed}
		<AuthHeading
			title={mode === 'withToken' ? m.auth_signups_invite_only() : m.auth_signups_closed_title()}
		>
			{mode === 'withToken'
				? m.auth_signups_invite_only_description()
				: m.auth_signups_closed_description({ appName: $appConfigStore.appName })}
		</AuthHeading>
		<Button class={authPrimaryClass} href="/login">{m.auth_go_to_sign_in()}</Button>
	{:else if !passkeysSupported}
		<AuthHeading title={data.token ? m.auth_accept_invite() : m.signup()}>
			{m.auth_signup_passkeys_not_supported()}
		</AuthHeading>
		<Button class={authPrimaryClass} href="/login">{m.auth_go_to_sign_in()}</Button>
	{:else}
		<AuthHeading title={data.token ? m.auth_accept_invite() : m.signup()}>
			{error ?? m.auth_create_your_account({ appName: $appConfigStore.appName })}
		</AuthHeading>
		<SignupForm callback={handleSignup} submitLabel={m.auth_create_account()} />
		<div class="mt-3 flex flex-col items-center">
			<Button variant="link" class={authQuietClass} href="/login">{m.back()}</Button>
		</div>
	{/if}
</SignInWrapper>
