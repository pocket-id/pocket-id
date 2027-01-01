<script lang="ts" module>
	import { m } from '#lib/paraglide/messages.js';

	const HOUR = 60 * 60;

	export const expirations = () => [
		{ label: m.fifteen_minutes(), seconds: 15 * 60 },
		{ label: m.one_hour(), seconds: HOUR },
		{ label: m.twelve_hours(), seconds: HOUR * 12 },
		{ label: m.one_day(), seconds: HOUR * 24 },
		{ label: m.one_week(), seconds: HOUR * 24 * 7 },
		{ label: m.one_month(), seconds: HOUR * 24 * 30 }
	];
</script>

<script lang="ts">
	import { page } from '$app/state';
	import CopyButton from '#lib/components/copy-button.svelte';
	import Qrcode from '#lib/components/qrcode/qrcode.svelte';
	import { Button } from '@pocket-id/ui/button';
	import * as Dialog from '@pocket-id/ui/dialog';
	import * as Field from '@pocket-id/ui/field';
	import * as Select from '@pocket-id/ui/select';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import UserService from '#lib/services/user-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import type { User } from '#lib/types/user.type.ts';
	import { axiosErrorToast } from '#lib/utils/error-util.ts';
	import { toast } from 'svelte-sonner';

	let { user = $bindable() }: { user: User | null } = $props();

	const userService = new UserService();

	let seconds = $state(HOUR);
	let code = $state<string | null>(null);
	let expiresAt = $state<Date>();
	let busy = $state<'code' | 'email' | null>(null);
	let open = $derived(!!user);

	const name = $derived(user?.firstName || user?.displayName || '');
	const link = $derived(code && `${page.url.origin}/lc/${code}`);
	const expiration = $derived(expirations().find((e) => e.seconds === seconds)!);

	async function createCode() {
		const userId = user!.id;
		busy = 'code';
		try {
			const created = await userService.createOneTimeAccessToken(userId, seconds);
			// The dialog may have been closed and opened for another user in the meantime, who must not get this code
			if (user?.id !== userId) return;
			code = created;
			expiresAt = new Date(Date.now() + seconds * 1000);
		} catch (e) {
			axiosErrorToast(e);
		} finally {
			busy = null;
		}
	}

	async function sendEmail() {
		const recipient = user!;
		busy = 'email';
		try {
			await userService.requestOneTimeAccessEmailAsAdmin(recipient.id, seconds);
			toast.success(m.login_code_sent_to_email({ email: recipient.email ?? '' }));
			// The dialog may already be closed, or open for another user
			if (user?.id === recipient.id) close();
		} catch (e) {
			axiosErrorToast(e);
		} finally {
			busy = null;
		}
	}

	function close() {
		open = false;
	}

	// The content stays until the exit animation ends, so the dialog does not fall back to the first step while it fades out
	function reset() {
		user = null;
		code = null;
		seconds = HOUR;
	}
</script>

<Dialog.Root bind:open onOpenChangeComplete={(o) => !o && reset()}>
	<Dialog.Content>
		<Dialog.Header>
			<Dialog.Title>{m.login_code_for_name({ name: user?.displayName ?? '' })}</Dialog.Title>
			<Dialog.Description>{m.login_code_description({ name })}</Dialog.Description>
		</Dialog.Header>

		{#if !code}
			<Field.Field>
				<Field.Label for="login-code-expiration">{m.expires_after()}</Field.Label>
				<Select.Root
					type="single"
					value={String(seconds)}
					onValueChange={(v) => v && (seconds = Number(v))}
				>
					<Select.Trigger id="login-code-expiration" class="w-full">
						{expiration.label}
					</Select.Trigger>
					<Select.Content>
						{#each expirations() as option (option.seconds)}
							<Select.Item value={String(option.seconds)}>{option.label}</Select.Item>
						{/each}
					</Select.Content>
				</Select.Root>
			</Field.Field>
			<Dialog.Footer>
				<Button variant="ghost" onclick={close}>{m.cancel()}</Button>
				{#if $appConfigStore.smtpEnabled && user?.email}
					<Button
						variant="secondary"
						isLoading={busy === 'email'}
						disabled={!!busy}
						onclick={sendEmail}
					>
						{m.send_by_email()}
					</Button>
				{/if}
				<Button isLoading={busy === 'code'} disabled={!!busy} onclick={createCode}>
					{m.create_code()}
				</Button>
			</Dialog.Footer>
		{:else}
			<!-- The admin can hold the screen up for the person to scan, so the QR half stays light in both themes -->
			<div class="overflow-hidden rounded-lg border">
				<div class="bg-qr-bg flex flex-col items-center gap-3 px-6 pt-6 pb-5 text-[#121212]">
					<Qrcode value={link} size={168} class="p-0" />
					<p class="text-control font-semibold">{user?.displayName}</p>
				</div>
				<div
					class="bg-surface-sunken flex flex-col items-center gap-1 border-t px-6 py-5 text-center"
				>
					<p
						class="font-mono text-lg font-medium tracking-wider break-all"
						data-testid="login-code"
					>
						{code}
					</p>
					<p class="text-caption text-fg-muted tabular-nums">
						{m.expires_in_duration_at_time({
							duration: expiration.label,
							time: expiresAt!.toLocaleTimeString(getLocale(), {
								hour: '2-digit',
								minute: '2-digit'
							})
						})}
					</p>
				</div>
			</div>
			<div class="grid grid-cols-2 gap-2">
				<CopyButton labeled value={code} label={m.copy_code()} text={m.copy_code()} />
				<CopyButton labeled value={link!} label={m.copy_link()} text={m.copy_link()} />
			</div>
			<Dialog.Footer>
				<Button onclick={close}>{m.done()}</Button>
			</Dialog.Footer>
		{/if}
	</Dialog.Content>
</Dialog.Root>
