let outdatedPasskeyId = $state<string>();
let finishAsking: (() => void) | undefined;

// A sign-in with a passkey of the previous domain waits here until the person has replaced the passkey or decided to do it later
export const passkeyMove = {
	get outdatedPasskeyId() {
		return outdatedPasskeyId;
	},
	// Resolves right away when the passkey doesn't have to be replaced
	async ask(passkeyId: string | undefined) {
		if (!passkeyId) return;
		outdatedPasskeyId = passkeyId;
		await new Promise<void>((resolve) => (finishAsking = resolve));
	},
	finish() {
		finishAsking?.();
		passkeyMove.dismiss();
	},
	// A page left while asking never continues its sign-in, and the next one asks again
	dismiss() {
		outdatedPasskeyId = undefined;
		finishAsking = undefined;
	}
};
