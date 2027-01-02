import type { Component } from 'svelte';
import { writable } from 'svelte/store';
import type {
	AnyFormattedMessage,
	AnyMessage,
	FormattedMessageProps
} from '#lib/components/formatted-message/index.js';

type ConfirmAction = {
	label?: string;
	destructive?: boolean;
	// Destructive confirms lead with this icon (a trash can unless given) so they never depend on color alone
	icon?: Component;
	action: () => unknown;
};

interface ConfirmDialogState {
	open: boolean;
	title: string;
	message: string | AnyFormattedMessage;
	confirm: ConfirmAction;
}

export const confirmDialogStore = writable<ConfirmDialogState>({
	open: false,
	title: '',
	message: '',
	confirm: {
		action: () => {}
	}
});

export function openConfirmDialog<TMessage extends AnyMessage = AnyMessage>({
	title,
	message,
	confirm
}: {
	title: string;
	message: string | FormattedMessageProps<TMessage>;
	confirm: ConfirmAction;
}) {
	confirmDialogStore.set({ open: true, title, message, confirm });
}
