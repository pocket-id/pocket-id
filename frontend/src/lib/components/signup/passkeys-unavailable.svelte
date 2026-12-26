<script lang="ts">
	import AuthHeading from '#lib/components/auth/auth-heading.svelte';
	import { authPrimaryClass, authQuietClass } from '#lib/components/auth/auth-util.ts';
	import { m } from '#lib/paraglide/messages.js';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import { Button } from '@pocket-id/ui/button';

	let {
		title,
		showSignIn = false,
		onContinue
	}: {
		title: string;
		showSignIn?: boolean;
		// Left out when login codes by email can't let the new account in either, so nobody creates one they could never sign in to
		onContinue?: () => void;
	} = $props();
</script>

<AuthHeading {title}>
	{#if !onContinue}
		{m.auth_signup_passkeys_not_supported()}
	{:else if $appConfigStore.emailLoginCodes === 'optIn'}
		{m.auth_signup_passkeys_or_opt_in_login_codes()}
	{:else}
		{m.auth_signup_passkeys_or_login_codes()}
	{/if}
</AuthHeading>
<div class="flex flex-col items-center gap-3">
	{#if showSignIn}
		<Button class={authPrimaryClass} href="/login">{m.auth_go_to_sign_in()}</Button>
	{/if}
	{#if onContinue}
		<Button
			variant={showSignIn ? 'link' : 'secondary'}
			class={showSignIn ? authQuietClass : authPrimaryClass}
			onclick={onContinue}
		>
			{m.auth_continue_anyway()}
		</Button>
	{/if}
</div>
