import { WebAuthnError } from '@simplewebauthn/browser';
import { goto } from '$app/navigation';
import { match } from '$app/paths';
import { page } from '$app/state';
import { m } from '#lib/paraglide/messages.js';
import { cssMs } from '#lib/utils/style.ts';
import { getContext, setContext } from 'svelte';
import type { Attachment } from 'svelte/attachments';

// The tiles also appear in dialogs and previews, so only login-wrapper turns the login widget's header on for the steps inside it
const loginWidgetContext = Symbol('login-widget');

export function setLoginWidget(active: () => boolean) {
	setContext(loginWidgetContext, active);
}

export function getLoginWidget(): () => boolean {
	return getContext<(() => boolean) | undefined>(loginWidgetContext) ?? (() => false);
}

// The sign-in preview of the appearance settings renders the real steps, which then show the draft instead of the saved appearance
const authPreviewContext = Symbol('auth-preview');

// Steps rendered into a frame lay out for the size of that frame, which the scripts of this window can't measure on their own
export type AuthPreview = { viewport?: { width: number; height: number } };

export function setAuthPreview(preview: AuthPreview) {
	setContext(authPreviewContext, preview);
}

export function getAuthPreview() {
	return getContext<AuthPreview | undefined>(authPreviewContext);
}

// The one filled button of an auth step, full width and taller in the desktop card
// The login widget rounds it into a pill from the medium corner radius on, while a square or subtle radius still shows
export const authPrimaryClass =
	'h-(--h-xl) w-full text-heading sm:h-13 in-data-login-widget:rounded-[calc(32px*var(--tile-radius-scale,1))]';

// Every other path on an auth step is a quiet text action with a full-height hit area
// The login widget lists them as centered links in the primary color
export const authQuietClass =
	'h-(--h-xl) px-3 text-body font-normal text-fg-muted hover:text-fg aria-busy:text-fg-muted in-data-login-widget:h-8 in-data-login-widget:self-center in-data-login-widget:px-0 in-data-login-widget:text-(--widget-link) in-data-login-widget:hover:underline in-data-login-widget:underline-offset-4';

// The primary action of an auth step takes focus so Enter works right away, but the ring only shows once a key is pressed
export const focusPrimary: Attachment<HTMLElement> = (node) => {
	// The login widget's decision already sticks to the bottom of its card, so scrolling to it would only push the logo out of view
	node.focus({ focusVisible: false, preventScroll: !!node.closest('[data-login-widget]') });

	// Chrome keeps a focus taken without a ring ringless through later key presses, so the first one focuses it again
	function showFocusRing() {
		if (document.activeElement !== node || node.matches(':focus-visible')) return;
		node.blur();
		node.focus();
	}
	window.addEventListener('keydown', showFocusRing);
	return () => window.removeEventListener('keydown', showFocusRing);
};

// Other ways to sign in carries the current page, so signing in there returns to the app that asked
export function alternativeSignInHref() {
	return page.url.pathname === '/login'
		? `/login/alternative${page.url.search}`
		: `/login/alternative?redirect=${encodeURIComponent(page.url.pathname + page.url.search)}`;
}

// Leaving other ways to sign in returns to an app's sign-in step when that step sent the person there, since /login would drop the app
export function leaveAlternativeSignInHref() {
	const redirect = page.url.searchParams.get('redirect');
	return redirect && /^\/(interaction|device)([?#]|$)/.test(redirect)
		? redirect
		: `/login${page.url.search}`;
}

// Closing the browser's passkey prompt is the person's choice, so it reads as information rather than an error
export function isPasskeyPromptClosed(e: unknown) {
	return (
		e instanceof WebAuthnError &&
		(e.code === 'ERROR_CEREMONY_ABORTED' ||
			(e.cause as Error | undefined)?.name === 'NotAllowedError')
	);
}

export function takingYouMessage(redirect?: string | null) {
	return !redirect || redirect.startsWith('/settings')
		? m.auth_taking_you_to_your_account()
		: m.auth_taking_you_back();
}

export async function goToRedirect(redirect: string) {
	const url = new URL(redirect, location.origin);
	if (url.origin !== location.origin) throw new Error('Redirect target is not on this origin');
	if (await match(url)) return goto(url);
	location.assign(url);
}

// The success tile shows for a moment before the page moves on
export function successHold() {
	return new Promise((resolve) => setTimeout(resolve, cssMs('--t-success-hold')));
}

// The address a login code was just emailed to, so the code page can say where to look and resend it
export const emailedLoginCode = { sentTo: '' };
