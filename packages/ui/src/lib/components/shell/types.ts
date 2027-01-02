import type { Component, Snippet } from 'svelte';

export type NavItem = {
	href: string;
	label: string;
	icon: Component<{ class?: string }>;
};
export type NavGroup = { label: string; items: NavItem[] };

export type ShellProps = {
	groups: NavGroup[];
	// The destination that holds the current page, which activeHref finds
	current?: string;
	// The app's name beside its logo
	name: string;
	// What the classic layout's header shows instead of the name
	title?: string;
	logo: Snippet<[className: string]>;
	// The photo behind the backdrop layout
	background?: string;
	// Null hides the account menu, such as while signing out
	user: { name: string; email?: string; picture: string; initial?: string } | null;
	// What the account menu offers between the user and signing out
	// A menu opened at the top of the page has no room beside it, so its options sit inline instead of in a submenu
	menu?: Snippet<[inline: boolean]>;
	onSignOut: () => void;
	// The running version with its product name, such as "Pocket ID 2.1.0"
	version?: string;
	// A newer version, which replaces the running one in the navigation
	update?: { version: string; href: string };
	// Shows the search button
	onSearch?: () => void;
	children: Snippet;
};

// What a layout's navigation parts take, which is everything but the page
export type NavProps = Omit<ShellProps, 'children'>;
