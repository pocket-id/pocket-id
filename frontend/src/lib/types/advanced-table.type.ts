import type { MenuAction } from '@pocket-id/ui/actions-menu';
import type { Snippet } from 'svelte';

export type AdvancedTableColumn<T extends Record<string, any>> = {
	label: string;
	column?: keyof T & string;
	key?: string;
	value?: (item: T) => string | number | boolean | undefined;
	cell?: Snippet<[{ item: T }]>;
	sortable?: boolean;
	filterableValues?: {
		label: string;
		value: string | boolean;
	}[];
	hidden?: boolean;
	// The table width in pixels below which the column gives way
	hideBelow?: 520 | 760 | 900;
};
export type CreateAdvancedTableActions<T extends Record<string, any>> = (
	item: T
) => AdvancedTableAction<T>[];

export type AdvancedTableAction<T> = MenuAction<T> & {
	onClick: (item: T) => void;
	// What a click on the row itself does
	primary?: boolean;
};
