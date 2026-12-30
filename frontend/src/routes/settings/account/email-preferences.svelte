<script lang="ts">
	import OptionSelect from '#lib/components/form/option-select.svelte';
	import SettingRow from '#lib/components/setting-row.svelte';
	import { Button } from '@pocket-id/ui/button';
	import { Switch } from '@pocket-id/ui/switch';
	import { m } from '#lib/paraglide/messages.js';
	import UserService from '#lib/services/user-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import type { User, UserPreferences } from '#lib/types/user.type.ts';
	import { clickGuard } from '#lib/utils/click-guard-util.ts';
	import { axiosErrorToast } from '#lib/utils/error-util.ts';
	import { loginCodesOffered } from '#lib/utils/login-code-util.ts';
	import AlarmClockIcon from '~icons/solar/alarm-bold-duotone';
	import BellIcon from '~icons/solar/bell-bold-duotone';
	import LetterIcon from '~icons/solar/letter-bold-duotone';

	// The page reads the preferences too, so the controls change them in place and go back when saving fails
	let {
		account,
		preferences = $bindable(),
		hasApiKeys,
		sendEmailVerification
	}: {
		account: User;
		preferences: UserPreferences;
		hasApiKeys: boolean;
		sendEmailVerification: () => Promise<void>;
	} = $props();

	const userService = new UserService();

	const notificationOptions = [
		{ value: 'disabled' as const, label: m.never() },
		{ value: 'always' as const, label: m.login_notification_always() },
		{
			value: 'unrecognizedBrowser' as const,
			label: m.login_notification_browser_recognition(),
			description: m.account_notify_unrecognized_browser_description()
		}
	];

	const showLoginCodes = $derived(loginCodesOffered(account, $appConfigStore));
	// A user who never chose gets the admin's default
	const loginCodesOn = $derived(
		preferences.emailLoginCodes ?? $appConfigStore.emailLoginCodes !== 'optIn'
	);

	async function save<K extends keyof UserPreferences>(key: K, value: UserPreferences[K]) {
		const previous = preferences[key];
		preferences[key] = value;
		try {
			await userService.updateCurrentPreferences({ [key]: value });
		} catch (e) {
			preferences[key] = previous;
			axiosErrorToast(e);
		}
	}
</script>

<!-- Emails need an address and a mail server, and login codes are only requested while admins allow it -->
{#if account.email}
	{#if $appConfigStore.smtpEnabled}
		<SettingRow
			title={m.account_sign_in_notifications()}
			description={m.account_sign_in_notifications_description()}
			icon={BellIcon}
		>
			{#snippet control(props)}
				<OptionSelect
					{...props}
					value={preferences.signInNotifications}
					options={notificationOptions}
					onValueChange={(value) => save('signInNotifications', value)}
				/>
			{/snippet}
		</SettingRow>
		{#if hasApiKeys}
			<SettingRow
				title={m.account_api_key_expiry_emails()}
				description={m.account_api_key_expiry_emails_description()}
				icon={AlarmClockIcon}
			>
				{#snippet control(props)}
					<Switch
						{...props}
						checked={preferences.apiKeyExpiryEmails}
						onCheckedChange={(checked) => save('apiKeyExpiryEmails', checked)}
					/>
				{/snippet}
			</SettingRow>
		{/if}
	{/if}
	{#if showLoginCodes}
		<SettingRow
			title={m.account_email_login_codes()}
			description={m.account_email_login_codes_description()}
			consequence={
				account.emailUnconfirmed
					? m.account_email_login_codes_unconfirmed_note({ email: account.email })
					: loginCodesOn
						? undefined
						: m.account_email_login_codes_off_note()
			}
			icon={LetterIcon}
		>
			{#snippet control(props)}
				{#if account.emailUnconfirmed}
					<Button
						variant="secondary"
						size="sm"
						aria-describedby={props['aria-describedby']}
						usePromiseLoading
						onclick={sendEmailVerification}
					>
						{m.send_email()}
					</Button>
				{:else}
					<!-- Whoever reads the mailbox could sign in once this is on -->
					<span class="inline-flex" {@attach clickGuard}>
						<Switch
							{...props}
							checked={loginCodesOn}
							onCheckedChange={(checked) => save('emailLoginCodes', checked)}
						/>
					</span>
				{/if}
			{/snippet}
		</SettingRow>
	{/if}
{/if}
