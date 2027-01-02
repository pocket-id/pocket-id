import { setMode } from 'mode-watcher';

// mode-watcher's own disableTransitions stays off because it also blocks transitions briefly at load, which cut the authorize animation short
export function setModeInstantly(mode: 'light' | 'dark' | 'system') {
	const root = document.documentElement;
	root.classList.add('theme-switching');
	setMode(mode);
	requestAnimationFrame(() =>
		requestAnimationFrame(() => root.classList.remove('theme-switching'))
	);
}
