import type { Attachment } from 'svelte/attachments';

// Long enough for the second press of a double-click to pass, and what Chrome uses for its own permission prompts
const GUARD_MS = 500;

// Ignores clicks on an element right after it appears and whenever the window comes to the front
// Another site can cover this page with a window that closes on the first press of a double-click, so the second press would confirm something the person never saw
export const clickGuard: Attachment<HTMLElement> = (node) => {
	let timer: ReturnType<typeof setTimeout> | undefined;

	function arm() {
		clearTimeout(timer);
		node.style.pointerEvents = 'none';
		timer = setTimeout(() => {
			timer = undefined;
			node.style.pointerEvents = '';
		}, GUARD_MS);
	}

	// Someone who is lured into clicking or pressing Enter quickly many times must pause first
	function onPointerDown() {
		if (timer) arm();
	}

	// A key that is still held from another window must be released first
	// Other keys don't click, so typing a code and confirming it right away keeps working
	function onKeyDown(event: KeyboardEvent) {
		if (event.repeat || (timer && (event.key === 'Enter' || event.key === ' '))) arm();
	}

	// Keys and submitted forms click without a pointer, and the click can arrive before the window's focus event
	function onClick(event: MouseEvent) {
		if (!timer && document.hasFocus()) return;
		event.preventDefault();
		event.stopPropagation();
	}

	arm();
	window.addEventListener('focus', arm);
	document.addEventListener('visibilitychange', arm);
	window.addEventListener('pointerdown', onPointerDown, true);
	window.addEventListener('keydown', onKeyDown, true);
	node.addEventListener('click', onClick, true);
	return () => {
		clearTimeout(timer);
		window.removeEventListener('focus', arm);
		document.removeEventListener('visibilitychange', arm);
		window.removeEventListener('pointerdown', onPointerDown, true);
		window.removeEventListener('keydown', onKeyDown, true);
		node.removeEventListener('click', onClick, true);
	};
};
