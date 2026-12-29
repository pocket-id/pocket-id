<script lang="ts">
	import { goto } from '$app/navigation';
	import EmailVerificationStateBox from '#lib/components/email-verification-state-box.svelte';
	import ProfilePictureSettings from '#lib/components/form/profile-picture-settings.svelte';
	import FormattedMessage from '#lib/components/formatted-message.svelte';
	import HashTabs from '#lib/components/hash-tabs.svelte';
	import AttentionBanner, { type BannerItem } from '#lib/components/attention-banner.svelte';
	import SettingRow from '#lib/components/setting-row.svelte';
	import * as Tabs from '@pocket-id/ui/tabs';
	import { m } from '#lib/paraglide/messages.js';
	import UserService from '#lib/services/user-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import userStore from '#lib/stores/user-store.ts';
	import { isEmailVerificationPending } from '#lib/utils/email-verification-util.ts';
	import { axiosErrorToast } from '#lib/utils/error-util.ts';
	import { formatRelativeTime } from '#lib/utils/locale.util.ts';
	import { getsLoginCodes } from '#lib/utils/login-code-util.ts';
	import LanguagesIcon from '~icons/solar/translation-2-bold-duotone';
	import { toast } from 'svelte-sonner';
	import AccountForm from './account-form.svelte';
	import ApiKeysRow from './api-keys-row.svelte';
	import EmailPreferences from './email-preferences.svelte';
	import LocalePicker from './locale-picker.svelte';
	import PasskeyList from './passkey-list.svelte';

	let { data } = $props();

	const userService = new UserService();

	let tab = $state('profile');
	let passkeys = $state(data.passkeys);
	let passkeyList = $state<ReturnType<typeof PasskeyList>>();
	let preferences = $state(data.preferences);

	const user = $derived($userStore ?? data.account);
	const emailRequired = $derived(isEmailVerificationPending(user, $appConfigStore));
	// API keys stay out of reach until the email is verified, so the tab would only lead to failing requests
	const showDevelopers = $derived(data.features?.apiKeys.enabled && !emailRequired);

	// Passkeys of the previous domain stop working once the move is finished, so they don't count as a way to sign in
	const currentPasskeys = $derived(passkeys.filter((p) => !p.outdated));
	const passkeysToReplace = $derived(passkeys.filter((p) => p.outdated && !p.replaced).length);

	const tasks = $derived.by(() => {
		const list: BannerItem[] = [];
		if (
			$appConfigStore.emailVerification !== 'disabled' &&
			!user.emailVerified &&
			(user.email || emailRequired)
		) {
			const deadline = user.emailVerificationDeadline;
			list.push({
				tone: emailRequired ? 'destructive' : 'warning',
				title: emailRequired
					? m.email_verification_required_warning()
					: m.email_verification_warning(),
				description: emailRequired
					? [
							m.email_verification_only_page(),
							deadline &&
								m.email_verification_deadline_description({
									time: formatRelativeTime(deadline)
								})
						]
							.filter(Boolean)
							.join(' ')
					: m.email_verification_link_hint({ email: user.email ?? '' }),
				action: user.email ? { label: m.send_email(), run: sendEmailVerification } : undefined
			});
		}
		// A user who gets login codes by email can sign in without a passkey, so the passkey tasks would only nag
		if (!getsLoginCodes(user, preferences, $appConfigStore)) {
			if (passkeysToReplace > 0) {
				list.push({
					tone: 'warning',
					title: m.passkeys_need_to_be_replaced({ count: passkeysToReplace }),
					description: m.passkeys_need_to_be_replaced_description({
						appName: $appConfigStore.appName
					}),
					action:
						tab === 'passkeys'
							? undefined
							: { label: m.view_passkeys(), run: () => goto('#passkeys') }
				});
			} else if (currentPasskeys.length === 0) {
				list.push({
					tone: 'destructive',
					title: m.add_a_passkey(),
					description: m.auth_skip_passkey_description(),
					action: { label: m.add_passkey(), run: () => passkeyList!.createPasskey() }
				});
			} else if (
				currentPasskeys.length === 1 &&
				!isRecentlyDismissed(preferences.backupPasskeyReminderDismissedAt)
			) {
				list.push({
					tone: 'warning',
					title: m.add_backup_passkey(),
					description: m.add_backup_passkey_description({ name: currentPasskeys[0].name }),
					action: { label: m.add_passkey(), run: () => passkeyList!.createPasskey() },
					onDismiss: dismissBackupPasskeyReminder
				});
			}
		}
		// Blocking tasks go ahead of warnings
		return list.sort((a, b) => Number(b.tone === 'destructive') - Number(a.tone === 'destructive'));
	});

	// A dismissed reminder comes back after three months, so a single passkey doesn't stay unnoticed for good
	function isRecentlyDismissed(dismissedAt: string | null) {
		if (!dismissedAt) return false;
		const reminderReturnsAt = new Date(dismissedAt);
		reminderReturnsAt.setMonth(reminderReturnsAt.getMonth() + 3);
		return reminderReturnsAt > new Date();
	}

	function dismissBackupPasskeyReminder() {
		const previous = preferences.backupPasskeyReminderDismissedAt;
		const dismissedAt = new Date().toISOString();
		preferences.backupPasskeyReminderDismissedAt = dismissedAt;
		userService
			.updateCurrentPreferences({ backupPasskeyReminderDismissedAt: dismissedAt })
			.catch((e) => {
				preferences.backupPasskeyReminderDismissedAt = previous;
				axiosErrorToast(e);
			});
	}

	async function sendEmailVerification() {
		await userService
			.sendEmailVerification()
			.then(() => toast.success(m.email_verification_sent()))
			.catch(axiosErrorToast);
	}

	async function updateProfilePicture(image: File) {
		await userService
			.updateCurrentUsersProfilePicture(image)
			.then(() => toast.success(m.profile_picture_updated_successfully()))
			.catch(axiosErrorToast);
	}

	async function resetProfilePicture() {
		await userService
			.resetCurrentUserProfilePicture()
			.then(() => toast.success(m.profile_picture_has_been_reset()))
			.catch(axiosErrorToast);
	}
</script>

<svelte:head>
	<title>{m.my_account()}</title>
</svelte:head>

<div class="flex flex-col gap-8">
	<header class="flex items-center gap-4 sm:gap-6">
		<ProfilePictureSettings
			userId={data.account.id}
			isLdapUser={!!data.account.ldapId}
			ownAccount
			layout="avatar"
			class="size-20"
			updateCallback={updateProfilePicture}
			resetCallback={resetProfilePicture}
		/>
		<div class="flex min-w-0 flex-col gap-1">
			<p class="text-caption text-fg-muted">{m.my_account()}</p>
			<h1 class="font-display text-display-m text-fg max-sm:text-display-s wrap-anywhere">
				{user.displayName}
			</h1>
			<p
				class="text-control text-fg-muted flex flex-wrap items-baseline gap-x-2 gap-y-1 wrap-anywhere"
			>
				<span dir="ltr">@{user.username}</span>
				{#if user.email}
					<span class="min-w-0 max-sm:basis-full">
						<span aria-hidden="true" class="me-2 max-sm:hidden">·</span>{user.email}
					</span>
				{/if}
			</p>
		</div>
	</header>

	<!-- Svelte leaves anchor nodes behind, so :empty never matches and the wrapper hides when it holds no element -->
	<div class="flex flex-col gap-3 not-has-[*]:hidden">
		<EmailVerificationStateBox />
		<AttentionBanner items={tasks} />
	</div>

	<!-- Inactive panels stay mounted, so unsaved profile edits survive a look at another tab -->
	<HashTabs bind:value={tab} class="gap-10">
		<div class="shadow-[inset_0_-1px_0_var(--border)]">
			<div class="scroll-fade-x [scrollbar-width:none] overflow-x-auto">
				<Tabs.List variant="line" class="shadow-none max-sm:gap-4" aria-label={m.my_account()}>
					<Tabs.Trigger value="profile">{m.profile()}</Tabs.Trigger>
					<Tabs.Trigger value="passkeys">
						{m.passkeys()}
						<span class="text-fg-muted tabular-nums">{passkeys.length}</span>
					</Tabs.Trigger>
					<Tabs.Trigger value="preferences">{m.preferences()}</Tabs.Trigger>
					{#if showDevelopers}
						<Tabs.Trigger value="developers">{m.developers()}</Tabs.Trigger>
					{/if}
				</Tabs.List>
			</div>
		</div>

		<Tabs.Content value="profile">
			<AccountForm account={data.account} pendingEmailChange={data.pendingEmailChange} />
		</Tabs.Content>

		<Tabs.Content value="passkeys">
			<PasskeyList bind:this={passkeyList} bind:passkeys />
		</Tabs.Content>

		<!-- Rows bring their own vertical padding, so the first one is pulled up until its text starts at the panel top like the Profile form -->
		<Tabs.Content value="preferences" class="*:first:-mt-4">
			<SettingRow title={m.language()} icon={LanguagesIcon}>
				{#snippet description()}
					<FormattedMessage
						message={m.language_crowdin_description}
						links={{ link: 'https://crowdin.com/project/pocket-id' }}
					/>
				{/snippet}
				{#snippet control(props)}
					<LocalePicker {...props} />
				{/snippet}
			</SettingRow>
			{#await data.apiKeyCount then apiKeyCount}
				<EmailPreferences
					account={user}
					bind:preferences
					hasApiKeys={apiKeyCount > 0}
					{sendEmailVerification}
				/>
			{/await}
		</Tabs.Content>

		{#if showDevelopers}
			<Tabs.Content value="developers" class="*:first:-mt-4">
				<ApiKeysRow count={data.apiKeyCount} />
			</Tabs.Content>
		{/if}
	</HashTabs>
</div>
