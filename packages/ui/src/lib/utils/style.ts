import { clsx, type ClassValue } from 'clsx';
import { extendTailwindMerge } from 'tailwind-merge';

// The type scale defines text-* sizes that tailwind-merge would otherwise read as text colors and drop
const twMerge = extendTailwindMerge({
	extend: {
		classGroups: {
			'font-size': [
				{
					text: [
						'display-l',
						'display-m',
						'display-s',
						'title',
						'heading',
						'body-l',
						'body',
						'control',
						'caption',
						'micro',
						'mono',
						'mono-s',
						'code-cell'
					]
				}
			]
		}
	}
});

export function cn(...inputs: ClassValue[]) {
	return twMerge(clsx(inputs));
}

export type WithoutChild<T> = T extends { child?: any } ? Omit<T, 'child'> : T;
export type WithoutChildren<T> = T extends { children?: any } ? Omit<T, 'children'> : T;
export type WithoutChildrenOrChild<T> = WithoutChildren<WithoutChild<T>>;
export type WithElementRef<T, U extends HTMLElement = HTMLElement> = T & { ref?: U | null };

// bits-ui gives its menus, popovers, tooltips and scroll areas dir="ltr" unless told otherwise, which would lay them out left to right on a right-to-left page
export function documentDir(): 'ltr' | 'rtl' {
	return typeof document !== 'undefined' && document.documentElement.dir === 'rtl' ? 'rtl' : 'ltr';
}

export function cssVar(name: string) {
	return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
}

// Durations and holds come from the motion tokens, which collapse to zero under reduced motion
// The production build minifies `280ms` to `.28s`, so both units have to be read
export function cssMs(name: string) {
	const value = cssVar(name);
	return (parseFloat(value) || 0) * (value.endsWith('ms') ? 1 : 1000);
}
