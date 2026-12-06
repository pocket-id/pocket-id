import { getLocale, setLocale as setParaglideLocale, type Locale } from '#lib/paraglide/runtime.js';
import { z } from 'zod/v4';
import { validationErrorMap } from './validation-error-util';

const rtlLocales: Locale[] = ['ar'];

// Only the matching file is downloaded, and a language Zod lacks keeps its English messages
const zodLocales = import.meta.glob<typeof import('zod/v4/locales/en.js')>([
	'../../../node_modules/zod/v4/locales/*.js',
	'!**/index.js'
]);

export async function setLocale(locale: Locale, reload = true) {
	await setLocaleForLibraries(locale);
	setParaglideLocale(locale, { reload });
}

export async function setLocaleForLibraries(locale: Locale = getLocale()) {
	document.documentElement.lang = locale;
	document.documentElement.dir = rtlLocales.includes(locale) ? 'rtl' : 'ltr';

	z.config({ customError: validationErrorMap });
	// Zod names Norwegian Bokmål "no"
	const zodLocale =
		zodLocales[`../../../node_modules/zod/v4/locales/${locale === 'nb' ? 'no' : locale}.js`];
	if (!zodLocale) return;
	try {
		z.config((await zodLocale()).default());
	} catch (e) {
		console.warn(`Failed to load zod locale for ${locale}:`, e);
	}
}

// Picks the largest unit that fits, so a date reads as "3 hours ago" or "in 2 days"
const relativeTimeUnits: [Intl.RelativeTimeFormatUnit, number][] = [
	['year', 365 * 24 * 60 * 60],
	['month', 30 * 24 * 60 * 60],
	['day', 24 * 60 * 60],
	['hour', 60 * 60],
	['minute', 60],
	['second', 1]
];

export function formatRelativeTime(date: Date | string) {
	const seconds = (new Date(date).getTime() - Date.now()) / 1000;
	const [unit, unitSeconds] =
		relativeTimeUnits.find(([, unitSeconds]) => Math.abs(seconds) >= unitSeconds) ??
		relativeTimeUnits.at(-1)!;
	return new Intl.RelativeTimeFormat(getLocale(), { numeric: 'auto' }).format(
		Math.round(seconds / unitSeconds),
		unit
	);
}

// Lists are joined the way the current language joins them, e.g. "A, B and C" or "A、B和C"
export function formatList(items: string[]) {
	return new Intl.ListFormat(getLocale(), { type: 'conjunction' }).format(items);
}

// Long lists name the first few and let the last entry count the rest, so a note stays short
export function formatNames(names: string[], limit: number, rest: (count: number) => string) {
	if (names.length <= limit) return formatList(names);
	return formatList([...names.slice(0, limit - 1), rest(names.length - limit + 1)]);
}
