import { getContext, setContext } from 'svelte';

// Functions rather than strings, so a locale switch re-renders without setting the labels again
const englishLabels = {
	accountMenu: () => 'Account menu',
	add: () => 'Add',
	addAnother: () => 'Add another',
	advanced: () => 'Advanced',
	breadcrumb: () => 'Breadcrumb',
	cancel: () => 'Cancel',
	changedFromTheDefault: () => 'Changed from the default',
	close: () => 'Close',
	collapseSidebar: () => 'Collapse sidebar',
	configSetByEnv: () => 'Set by an environment variable',
	confirm: () => 'Confirm',
	copied: () => 'Copied',
	copy: () => 'Copy',
	countChanged: ({ count }: { count: number }) => `${count} changed`,
	countUnsavedChanges: ({ count }: { count: number }) =>
		`${count} unsaved ${count === 1 ? 'change' : 'changes'}`,
	days: () => 'Days',
	discard: () => 'Discard',
	dismiss: () => 'Dismiss',
	docs: () => 'Docs',
	durationUnitFor: ({ name }: { name: string }) => `${name} unit`,
	expandSidebar: () => 'Expand sidebar',
	hide: () => 'Hide',
	hours: () => 'Hours',
	logo: () => 'Logo',
	main: () => 'Main',
	menu: () => 'Menu',
	minutes: () => 'Minutes',
	nameLogo: ({ name }: { name: string }) => `${name} logo`,
	next: () => 'Next',
	noItemsFound: () => 'No items found',
	optional: () => 'Optional',
	pageSize: () => 'Page size',
	pagination: () => 'Pagination',
	// The tags print the numbers in bold
	paginationRange: ({ from, to, total }: { from: number; to: number; total: number }) =>
		`<b>${from}–${to}</b> of <b>${total}</b>`,
	perPage: ({ count }: { count: number }) => `${count} per page`,
	previous: () => 'Previous',
	removeUrl: ({ identifier }: { identifier: string | number }) => `Remove URL ${identifier}`,
	resetSettingToDefault: ({ setting }: { setting: string }) => `Reset ${setting} to default`,
	resetToDefault: () => 'Reset to default',
	resizeSidebar: () => 'Resize sidebar',
	save: () => 'Save',
	saveOrDiscardBeforeLeaving: () => 'Save or discard before leaving',
	search: () => 'Search…',
	searchOrJumpTo: () => 'Search or jump to…',
	selectADate: () => 'Select a date',
	selectAnOption: () => 'Select an option',
	show: () => 'Show',
	signOut: () => 'Sign out',
	thingsNeedYourAttention: ({ count }: { count: number }) =>
		count === 1 ? '1 thing needs your attention' : `${count} things need your attention`,
	unsavedChanges: () => 'Unsaved changes',
	updateAvailable: () => 'Update available'
};

export type UiLabels = typeof englishLabels;

const key = Symbol('ui-labels');

// Call during component initialization, usually in the root layout, to translate the labels the components render themselves
// A label that is left out stays English
export function setUiLabels(labels: Partial<UiLabels>) {
	setContext(key, { ...englishLabels, ...labels });
}

export function getUiLabels(): UiLabels {
	return getContext<UiLabels>(key) ?? englishLabels;
}
