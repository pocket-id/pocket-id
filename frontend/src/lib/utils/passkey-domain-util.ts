import appConfigStore from '#lib/stores/application-configuration-store.ts';
import { get } from 'svelte/store';

const storageKey = 'has-passkey-for-current-domain';

// While Pocket ID moves to a new domain people have passkeys of both, but a browser prompt only covers one and can't tell which one is there
// So a browser is asked for the previous domain's passkey until one of the current domain has worked in it
export function asksPreviousDomainFirst() {
	return !!get(appConfigStore).previousPasskeyDomain && localStorage.getItem(storageKey) !== 'true';
}

export function rememberPasskeyDomain(isCurrent: boolean) {
	localStorage.setItem(storageKey, String(isCurrent));
}
