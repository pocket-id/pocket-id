<script lang="ts">
	import AuthHeading from '#lib/components/auth/auth-heading.svelte';
	import AuthTile from '#lib/components/auth/auth-tile.svelte';
	import {
		authPrimaryClass,
		authQuietClass,
		isPasskeyPromptClosed
	} from '#lib/components/auth/auth-util.ts';
	import FormattedMessage from '#lib/components/formatted-message.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import WebAuthnService from '#lib/services/webauthn-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import { passkeyMove } from '#lib/stores/passkey-move-store.svelte.ts';
	import { getWebauthnErrorMessage } from '#lib/utils/error-util.ts';
	import { cssMs } from '#lib/utils/style.ts';
	import { Button } from '@pocket-id/ui/button';
	import { onDestroy } from 'svelte';
	import { fade } from 'svelte/transition';

	const webauthnService = new WebAuthnService();

	let isLoading = $state(false);
	let failure: { message: string; closed: boolean } | undefined = $state();

	onDestroy(passkeyMove.dismiss);

	async function createPasskey() {
		failure = undefined;
		isLoading = true;
		try {
			await webauthnService.createCredential(passkeyMove.outdatedPasskeyId);
			passkeyMove.finish();
		} catch (e) {
			failure = { message: getWebauthnErrorMessage(e), closed: isPasskeyPromptClosed(e) };
		}
		isLoading = false;
	}
</script>

<!-- The person is already signed in, so a passkey that can't be created never keeps them out -->
<div class="flex flex-col" in:fade={{ duration: cssMs('--dur-base') }}>
	<AuthTile warning={!failure} error={!!failure} />
	<AuthHeading title={m.passkey_move_title()}>
		{#if failure}
			{failure.closed ? m.auth_passkey_prompt_closed() : failure.message}
		{:else}
			<FormattedMessage
				message={m.passkey_move_description}
				inputs={{ appName: $appConfigStore.appName, domain: location.hostname }}
			/>
		{/if}
	</AuthHeading>
	<div class="flex flex-col items-center gap-3">
		<Button class={authPrimaryClass} {isLoading} onclick={createPasskey}>
			{failure ? m.try_again() : m.passkey_move_create()}
		</Button>
		<Button variant="link" class={authQuietClass} disabled={isLoading} onclick={passkeyMove.finish}>
			{m.passkey_move_later()}
		</Button>
	</div>
</div>
