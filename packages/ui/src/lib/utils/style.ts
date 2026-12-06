import { clsx, type ClassValue } from 'clsx';
import { extendTailwindMerge } from 'tailwind-merge';
import { defaultConfig } from 'tailwind-variants';

// The type scale defines text-* sizes that tailwind-merge would otherwise read as text colors and drop
const twMergeConfig = {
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
};

const twMerge = extendTailwindMerge(twMergeConfig);
defaultConfig.twMergeConfig = twMergeConfig;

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
