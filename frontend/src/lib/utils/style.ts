export function cssVar(name: string) {
	return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
}

// Durations and holds come from the motion tokens, which collapse to zero under reduced motion
// The production build minifies `280ms` to `.28s`, so both units have to be read
export function cssMs(name: string) {
	const value = cssVar(name);
	return (parseFloat(value) || 0) * (value.endsWith('ms') ? 1 : 1000);
}
