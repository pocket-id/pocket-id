<script lang="ts">
	import AuthHeading from '#lib/components/auth/auth-heading.svelte';
	import AuthTile from '#lib/components/auth/auth-tile.svelte';
	import SignInWrapper from '#lib/components/login-wrapper.svelte';
	import PasskeysUnavailable from '#lib/components/signup/passkeys-unavailable.svelte';
	import SignupForm from '#lib/components/signup/signup-form.svelte';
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

	const userService = new UserService();

	const passkeysSupported = browserSupportsWebAuthn();
	// Someone who can't add a passkey here can only sign in with codes sent to their email, so they learn that before creating the account
	const canContinue = loginCodesOffered({ isAdmin: true }, $appConfigStore);
	let showForm = $state(passkeysSupported);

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
			userService.signupInitialUser({ ...userData, locale: getLocale() })
		);

		if (result.error) {
			error = getAxiosErrorMessage(result.error);
			return;
		}

		await userStore.setUser(result.data);
		await goto('/signup/welcome');
	}
</script>

<svelte:head>
	<title>{m.auth_set_up_pocket_id()}</title>
</svelte:head>

<SignInWrapper bind:this={wrapper}>
	<AuthTile
		icon={UserPlusIcon}
		warning={!showForm && canContinue}
		error={!!error || (!showForm && !canContinue)}
	/>
	{#if showForm}
		<AuthHeading title={m.auth_set_up_pocket_id()}>
			{error ?? m.auth_setup_description()}
		</AuthHeading>
		<SignupForm
			callback={handleSignup}
			submitLabel={m.auth_create_admin_account()}
			emailRequired={$appConfigStore.requireUserEmail || !passkeysSupported}
		/>
	{:else}
		<PasskeysUnavailable
			title={m.auth_set_up_pocket_id()}
			onContinue={canContinue ? continueToForm : undefined}
		/>
	{/if}
</SignInWrapper>
