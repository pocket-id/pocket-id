<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import AuthHeading from '#lib/components/auth/auth-heading.svelte';
	import AuthTile from '#lib/components/auth/auth-tile.svelte';
	import {
		authPrimaryClass,
		authQuietClass,
		emailedLoginCode
	} from '#lib/components/auth/auth-util.ts';
	import CodeLine from '#lib/components/auth/code-line.svelte';
	import SignInWrapper from '#lib/components/login-wrapper.svelte';
	import { Button } from '@pocket-id/ui/button';
	import { Input } from '@pocket-id/ui/input';
	import { Label } from '@pocket-id/ui/label';
	import { m } from '#lib/paraglide/messages.js';
	import UserService from '#lib/services/user-service.ts';
	import { getAxiosErrorMessage } from '#lib/utils/error-util.ts';
	import { preventDefault } from '#lib/utils/event-util.ts';
	import { createForm } from '#lib/utils/form-util.ts';
	import { emailSchema } from '#lib/utils/zod-util.ts';
	import { z } from 'zod/v4';
	import MailIcon from '~icons/solar/letter-bold-duotone';

	const { data } = $props();

	const userService = new UserService();
	const { inputs, ...form } = createForm(
		z.object({ email: emailSchema(m.auth_enter_a_full_email_address()) }),
		{ email: emailedLoginCode.sentTo }
	);

	let isLoading = $state(false);
	let error: string | undefined = $state();

	async function requestEmail() {
		const values = form.validate();
		if (!values) return;
		isLoading = true;
		error = undefined;
		try {
			await userService.requestOneTimeAccessEmailAsUnauthenticatedUser(values.email, data.redirect);
			emailedLoginCode.sentTo = values.email;
			await goto('/login/alternative/code' + page.url.search);
		} catch (e) {
			error = getAxiosErrorMessage(e);
		}
		isLoading = false;
	}
</script>

<svelte:head>
	<title>{m.auth_email_a_code()}</title>
</svelte:head>

<SignInWrapper>
	<AuthTile icon={MailIcon} error={!!error} />
	<AuthHeading title={m.auth_email_a_code()}>
		{error ?? m.auth_email_a_code_description()}
	</AuthHeading>
	<form onsubmit={preventDefault(requestEmail)} class="flex flex-col" novalidate>
		<Label for="email" class="mb-2">{m.email_address()}</Label>
		<Input
			id="email"
			type="email"
			autocomplete="email"
			class="h-(--h-xl)"
			bind:value={$inputs.email.value}
			oninput={() => ($inputs.email.error = null)}
			aria-invalid={!!$inputs.email.error}
			aria-describedby="email-line"
			autofocus
		/>
		<CodeLine id="email-line" tone={$inputs.email.error ? 'error' : undefined}>
			{$inputs.email.error}
		</CodeLine>
		<div class="mt-6 flex flex-col items-center gap-3">
			<Button type="submit" class={authPrimaryClass} {isLoading}>
				{error ? m.try_again() : m.auth_email_me_a_code()}
			</Button>
			<Button variant="link" class={authQuietClass} href={'/login/alternative' + page.url.search}>
				{m.back()}
			</Button>
		</div>
	</form>
</SignInWrapper>
