<script lang="ts">
	import AuthHeading from '#lib/components/auth/auth-heading.svelte';
	import AuthTile from '#lib/components/auth/auth-tile.svelte';
	import { authPrimaryClass } from '#lib/components/auth/auth-util.ts';
	import SignInWrapper from '#lib/components/login-wrapper.svelte';
	import { Button } from '@pocket-id/ui/button';
	import { m } from '#lib/paraglide/messages.js';
	import UserService from '#lib/services/user-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import { getAxiosErrorCode, getAxiosErrorMessage } from '#lib/utils/error-util.ts';
	import { page } from '$app/state';
	import MailIcon from '~icons/solar/letter-bold-duotone';

	const userService = new UserService();

	let isLoading = $state(false);
	let removed = $state(false);
	let linkInvalid = $state(false);
	let error: string | undefined = $state();

	// The person has to confirm, because mail scanners open the links in emails
	async function removeEmail() {
		isLoading = true;
		error = undefined;
		try {
			await userService.releaseEmail(page.url.searchParams.get('token') ?? '');
			removed = true;
		} catch (e) {
			// Another try can't help a link that expired or was used before, unlike a request that failed
			if (getAxiosErrorCode(e) === 'token_invalid_or_expired') linkInvalid = true;
			else error = getAxiosErrorMessage(e);
		}
		isLoading = false;
	}
</script>

<svelte:head>
	<title>{m.auth_remove_email()}</title>
</svelte:head>

<SignInWrapper>
	<AuthTile icon={MailIcon} success={removed} error={linkInvalid || !!error} />
	{#if removed}
		<AuthHeading title={m.auth_email_removed()}>{m.auth_email_removed_description()}</AuthHeading>
		<Button class={authPrimaryClass} href="/login">{m.auth_go_to_sign_in()}</Button>
	{:else if linkInvalid}
		<AuthHeading title={m.auth_link_invalid()}>
			{m.auth_remove_email_link_invalid_description()}
		</AuthHeading>
		<Button class={authPrimaryClass} href="/login">{m.auth_go_to_sign_in()}</Button>
	{:else}
		<AuthHeading title={m.auth_remove_email_confirm()}>
			{error ?? m.auth_remove_email_description({ appName: $appConfigStore.appName })}
		</AuthHeading>
		<Button class={authPrimaryClass} {isLoading} onclick={removeEmail}>
			{m.auth_remove_email()}
		</Button>
	{/if}
</SignInWrapper>
