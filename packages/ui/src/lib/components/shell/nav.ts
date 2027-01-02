import type { NavGroup } from './types.js';

// The most specific destination wins, so a page inside another destination's path only marks its own
export function activeHref(groups: NavGroup[], pathname: string) {
	return groups
		.flatMap((g) => g.items.map((i) => i.href))
		.filter((href) => pathname === href || pathname.startsWith(href + '/'))
		.sort((a, b) => b.length - a.length)[0];
}
