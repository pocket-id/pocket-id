<script lang="ts">
	import { beforeNavigate, onNavigate } from '$app/navigation';
	import { appearance } from '#lib/components/appearance/appearance.svelte.ts';
	import PasskeyMoveStep from '#lib/components/auth/passkey-move-step.svelte';
	import StaySignedInStep from '#lib/components/auth/stay-signed-in-step.svelte';
	import { appReveal } from '#lib/stores/app-reveal-store.svelte.ts';
	import { keepSignedIn } from '#lib/stores/keep-signed-in-store.svelte.ts';
	import { passkeyMove } from '#lib/stores/passkey-move-store.svelte.ts';
	import { cachedBackgroundImage } from '#lib/utils/cached-asset-util.ts';
	import { SignInFrame } from '@pocket-id/ui/auth';
	import type { ComponentProps } from 'svelte';

	let props: Omit<
		ComponentProps<typeof SignInFrame>,
		'layout' | 'background' | 'question'
	> = $props();

	let frame: SignInFrame;

	export function repin() {
		frame.repin();
	}

	beforeNavigate(() => frame.remember());

	// Leaving sign-up for the app unfolds the card into the app's surface, and the settings shell then fades in on it
	// onNavigate runs once the app's data has loaded, so the app swaps in the moment the card covers the screen
	onNavigate((navigation) => {
		if (
			!navigation.from?.route.id?.startsWith('/signup') ||
			!navigation.to?.route.id?.startsWith('/settings')
		) {
			return;
		}
		appReveal.pending = true;
		return frame.unfold();
	});
</script>

<!-- Every sign-in page asks in its own card, so the questions sit here instead of in each page -->
{#snippet movePasskey()}<PasskeyMoveStep />{/snippet}
{#snippet staySignedIn()}<StaySignedInStep />{/snippet}

<SignInFrame
	bind:this={frame}
	{...props}
	layout={appearance.saved.signInLayout}
	background={cachedBackgroundImage.getUrl()}
	question={
		passkeyMove.outdatedPasskeyId ? movePasskey : keepSignedIn.asking ? staySignedIn : undefined
	}
/>
