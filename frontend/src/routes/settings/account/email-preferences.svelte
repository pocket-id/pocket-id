<script lang="ts">
	import OptionSelect from '#lib/components/form/option-select.svelte';
	import SettingRow from '#lib/components/setting-row.svelte';
	import { Switch } from '@pocket-id/ui/switch';
	import { m } from '#lib/paraglide/messages.js';
	import UserService from '#lib/services/user-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import type { User, UserPreferences } from '#lib/types/user.type.ts';
	import { axiosErrorToast } from '#lib/utils/error-util.ts';
	import AlarmClockIcon from '~icons/solar/alarm-bold-duotone';
	import BellIcon from '~icons/solar/bell-bold-duotone';
	import LetterIcon from '~icons/solar/letter-bold-duotone';

	let {
		account,
		preferences: initialPreferences,
		hasApiKeys
	}: { account: User; preferences: UserPreferences; hasApiKeys: boolean } = $props();

	const userService = new UserService();

	// The controls save right away, so they keep their own state to go back to when saving fails
	let preferences = $state({ ...initialPreferences });

	const notificationOptions = [
		{ value: 'disabled' as const, label: m.never() },
		{ value: 'always' as const, label: m.login_notification_always() },
		{
			value: 'unrecognizedBrowser' as const,
			label: m.login_notification_browser_recognition(),
			description: m.account_notify_unrecognized_browser_description()
		}
	];

	// Admins can't get login codes by email while they are left out, and a user who never chose gets the admin's default
	const showLoginCodes = $derived(
		$appConfigStore.emailLoginCodes !== 'disabled' &&
			(!account.isAdmin || $appConfigStore.emailLoginCodesForAdmins)
	);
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
			consequence={loginCodesOn ? undefined : m.account_email_login_codes_off_note()}
			icon={LetterIcon}
		>
			{#snippet control(props)}
				<Switch
					{...props}
					checked={loginCodesOn}
					onCheckedChange={(checked) => save('emailLoginCodes', checked)}
				/>
			{/snippet}
		</SettingRow>
	{/if}
{/if}
