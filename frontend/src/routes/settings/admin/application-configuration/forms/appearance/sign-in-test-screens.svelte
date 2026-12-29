<script lang="ts" module>
	export type Screen = 'sign-in' | 'stay' | 'consent' | 'success' | 'failed';
</script>

<script lang="ts">
	import { appearance } from '#lib/components/appearance/appearance.svelte.ts';
	import ActionPanel from '#lib/components/auth/action-panel.svelte';
	import AuthHeading from '#lib/components/auth/auth-heading.svelte';
	import AuthTile from '#lib/components/auth/auth-tile.svelte';
	import {
		authPrimaryClass,
		authQuietClass,
		setAuthPreview,
		type AuthPreview
	} from '#lib/components/auth/auth-util.ts';
	import AuthorizeTiles from '#lib/components/auth/authorize-tiles.svelte';
	import StaySignedInStep from '#lib/components/auth/stay-signed-in-step.svelte';
	import IdentityRow from '#lib/components/identity-row.svelte';
	import SignInWrapper from '#lib/components/login-wrapper.svelte';
	import ScopeList from '#lib/components/scope-list.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import userStore from '#lib/stores/user-store.ts';
	import { Button } from '@pocket-id/ui/button';
	import { untrack } from 'svelte';
	import { prefersReducedMotion } from 'svelte/motion';
	import PasskeyIcon from '~icons/solar/key-minimalistic-bold-duotone';

	// The buttons only lead from one step to the next, nothing here signs in or grants anything
	let {
		screen = $bindable(),
		viewport
	}: {
		screen: Screen;
		// The size of the frame the steps are rendered into, they fill the window without one
		viewport?: AuthPreview['viewport'];
	} = $props();

	// svelte-ignore state_referenced_locally
	setAuthPreview({ viewport });

	const client = {
		id: 'preview',
		name: 'Grafana',
		hasLogo: false,
		hasDarkLogo: false,
		clientType: 'standard'
	} as const;
	const scopes = ['openid', 'email', 'profile', 'groups', 'offline_access'];
	let selectedScopes = $state([...scopes]);

	const authorizing = $derived(screen === 'consent' || screen === 'success');

	// The steps differ in height, so each one is centered anew like the page of its own it usually is
	let wrapper = $state<SignInWrapper>();
	$effect(() => {
		void screen;
		untrack(() => wrapper?.repin());
	});
</script>

<SignInWrapper bind:this={wrapper} wide={authorizing} done={screen === 'success'}>
	{#if screen === 'stay'}
		<StaySignedInStep onchoose={() => (screen = 'consent')} />
	{:else if authorizing}
		<AuthorizeTiles
			{client}
			success={screen === 'success'}
			motion={appearance.value.animations && !prefersReducedMotion.current}
		/>
		{#if screen === 'success'}
			<AuthHeading title={m.auth_signed_in()}>
				{m.auth_taking_you_to({ name: client.name })}
			</AuthHeading>
		{:else}
			<AuthHeading title={m.auth_allow_access()}>
				{m.auth_client_wants_your_account({ name: client.name })}
			</AuthHeading>
			{#if $userStore}
				<div class="mb-6">
					<IdentityRow user={$userStore} />
				</div>
			{/if}
		{/if}
	{:else}
		<AuthTile icon={PasskeyIcon} error={screen === 'failed'} />
		<AuthHeading title={m.sign_in_to_appname({ appName: $appConfigStore.appName })}>
			{screen === 'failed' ? m.auth_passkey_prompt_closed() : m.auth_confirm_its_you_to_continue()}
		</AuthHeading>
		<div class="flex flex-col items-center gap-3">
			<Button class={authPrimaryClass} onclick={() => (screen = 'stay')}>
				{screen === 'failed' ? m.try_again() : m.auth_sign_in_with_passkey()}
			</Button>
			<Button variant="link" class={authQuietClass}>{m.auth_other_ways_to_sign_in()}</Button>
		</div>
	{/if}

	{#snippet side()}
		{#if screen === 'success'}
			<div class="max-lg:hidden">
				<ScopeList scopes={selectedScopes} />
			</div>
		{:else if screen === 'consent'}
			<div class="mb-6">
				<ScopeList {scopes} bind:selectedScopes />
			</div>
		{/if}
	{/snippet}

	{#snippet actions()}
		{#if screen === 'consent'}
			<ActionPanel>
				<div class="flex flex-col items-center gap-3">
					<Button class={authPrimaryClass} onclick={() => (screen = 'success')}>
						<span class="truncate">{m.auth_continue_to({ name: client.name })}</span>
					</Button>
					<Button variant="link" class={authQuietClass} onclick={() => (screen = 'sign-in')}>
						{m.auth_dont_allow()}
					</Button>
				</div>
			</ActionPanel>
		{/if}
	{/snippet}
</SignInWrapper>
