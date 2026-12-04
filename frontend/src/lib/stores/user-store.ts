import type { User } from '#lib/types/user.type.ts';
import { setLocale } from '#lib/utils/locale.util.ts';
import { writable } from 'svelte/store';

const userStore = writable<User | null>(null);

const setUser = async (user: User) => {
	if (user.locale) {
		await setLocale(user.locale, false);
	}
	userStore.set(user);
};

// These keys hold what one account did on this browser, so whoever uses it next can't read them once nobody is signed in
const accountStorageKeys = ['palette-recent', 'my-apps-pinned', 'skip-passkey-setup-until'];

const clearUser = () => {
	userStore.set(null);
	for (const key of accountStorageKeys) localStorage.removeItem(key);
};

export default {
	subscribe: userStore.subscribe,
	setUser,
	clearUser
};
