<script lang="ts">
	import AuthHeading from '#lib/components/auth/auth-heading.svelte';
	import AuthTile from '#lib/components/auth/auth-tile.svelte';
	import { authPrimaryClass, authQuietClass } from '#lib/components/auth/auth-util.ts';
	import SignInWrapper from '#lib/components/login-wrapper.svelte';
	import PasskeysUnavailable from '#lib/components/signup/passkeys-unavailable.svelte';
	import SignupForm from '#lib/components/signup/signup-form.svelte';
	import { Button } from '@pocket-id/ui/button';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import UserService from '#lib/services/user-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import userStore from '#lib/stores/user-store.ts';
	import type { UserSignUp } from '#lib/types/user.type.ts';
	import { getAxiosErrorMessage } from '#lib/utils/error-util.ts';
	import { loginCodesOffered } from '#lib/utils/login-code-util.ts';
	import { tryCatch } from '#lib/utils/try-catch-util.ts';
	import { goto } from '$app/navigation';
	import { browserSupportsWebAuthn } from '@simplewebauthn/browser';
	import UserPlusIcon from '~icons/solar/user-plus-bold-duotone';

	let { data } = $props();
	const userService = new UserService();

	const mode = $appConfigStore.allowUserSignups;
	const closed = !data.token && mode !== 'open';
	const title = data.token ? m.auth_accept_invite() : m.signup();

	const passkeysSupported = browserSupportsWebAuthn();
	// Someone who can't add a passkey here can only sign in with codes sent to their email, so they learn that before creating the account
	const canContinue = loginCodesOffered({ isAdmin: false }, $appConfigStore);
	let showForm = $state(passkeysSupported);

	const passkeysUnavailable = $derived(!closed && !showForm);

	let wrapper = $state<SignInWrapper>();
	let error: string | undefined = $state();

	// The form is much taller than the warning, so it gets centered anew
	function continueToForm() {
		showForm = true;
		wrapper!.repin();
	}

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
		// Going through /login could show its signed-out version, which hovering a link to it has already loaded
		await goto('/settings');
	}
</script>

<svelte:head>
	<title>{m.signup()}</title>
</svelte:head>

<SignInWrapper bind:this={wrapper}>
	<AuthTile
		icon={UserPlusIcon}
		warning={passkeysUnavailable && canContinue}
		error={!!error || (passkeysUnavailable && !canContinue)}
	/>
	{#if closed}
		<AuthHeading
			title={mode === 'withToken' ? m.auth_signups_invite_only() : m.auth_signups_closed_title()}
		>
			{mode === 'withToken'
				? m.auth_signups_invite_only_description()
				: m.auth_signups_closed_description({ appName: $appConfigStore.appName })}
		</AuthHeading>
		<Button class={authPrimaryClass} href="/login">{m.auth_go_to_sign_in()}</Button>
	{:else if passkeysUnavailable}
		<PasskeysUnavailable {title} showSignIn onContinue={canContinue ? continueToForm : undefined} />
	{:else}
		<AuthHeading {title}>
			{error ?? m.auth_create_your_account({ appName: $appConfigStore.appName })}
		</AuthHeading>
		<SignupForm
			callback={handleSignup}
			submitLabel={m.auth_create_account()}
			emailRequired={$appConfigStore.requireUserEmail || !passkeysSupported}
		/>
		<div class="mt-3 flex flex-col items-center">
			<Button variant="link" class={authQuietClass} href="/login">{m.back()}</Button>
		</div>
	{/if}
</SignInWrapper>
