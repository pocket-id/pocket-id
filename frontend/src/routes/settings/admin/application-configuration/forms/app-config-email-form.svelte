<script lang="ts">
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.ts';
	import EnvOverrideLock from '#lib/components/env-override-lock.svelte';
	import FormInput from '#lib/components/form/form-input.svelte';
	import SettingRow from '#lib/components/setting-row.svelte';
	import SettingsCard from '#lib/components/settings-card.svelte';
	import { Badge } from '@pocket-id/ui/badge';
	import { Button } from '@pocket-id/ui/button';
	import { Switch } from '@pocket-id/ui/switch';
	import { m } from '#lib/paraglide/messages.js';
	import AppConfigService from '#lib/services/app-config-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import type { AllAppConfig } from '#lib/types/application-configuration.type.ts';
	import { axiosErrorToast } from '#lib/utils/error-util.ts';
	import { createForm, pickSchemaValues } from '#lib/utils/form-util.ts';
	import { trackFormChanges } from '#lib/utils/unsaved-changes-util.svelte.ts';
	import { emailSchema } from '#lib/utils/zod-util.ts';
	import BanIcon from '~icons/solar/forbidden-circle-bold';
	import AtSignIcon from '~icons/solar/mention-circle-bold-duotone';
	import BadgeCheckIcon from '~icons/solar/verified-check-bold-duotone';
	import CircleAlertIcon from '~icons/solar/danger-circle-bold-duotone';
	import LockIcon from '~icons/solar/lock-bold-duotone';
	import MailCheckIcon from '~icons/solar/letter-opened-bold-duotone';
	import SendIcon from '~icons/solar/letter-bold';
	import ShieldOffIcon from '~icons/solar/shield-cross-bold-duotone';
	import { tick } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { z } from 'zod/v4';
	import OptionSelect from '#lib/components/form/option-select.svelte';

	let {
		callback,
		appConfig,
		envOverrides
	}: {
		appConfig: AllAppConfig;
		envOverrides: Set<keyof AllAppConfig>;
		callback: (appConfig: Partial<AllAppConfig>) => Promise<void>;
	} = $props();

	const appConfigService = new AppConfigService();
	const appName = $derived($appConfigStore.appName);

	let smtpEnabled = $state(appConfig.smtpEnabled);

	// Enabling validates as if emails were already on, so it asks for the server fields every email needs
	let enabling = false;

	const tlsOptions = [
		{ value: 'none' as const, label: m.smtp_tls_none() },
		{ value: 'starttls' as const, label: 'StartTLS' },
		{ value: 'tls' as const, label: 'TLS' }
	];

	const emailVerificationOptions = [
		{ value: 'disabled' as const, label: m.config_off() },
		{
			value: 'optional' as const,
			label: m.email_verification_optional(),
			description: m.config_verification_optional_description()
		},
		{
			value: 'required' as const,
			label: m.email_verification_required(),
			description: m.config_verification_required_description()
		}
	];

	let isSendingTestEmail = $state(false);

	const requiredSmtpFields = ['smtpHost', 'smtpPort', 'smtpFrom'] as const;

	const formSchema = z
		.object({
			requireUserEmail: z.boolean(),
			emailsVerified: z.boolean(),
			smtpHost: z.string().optional(),
			smtpPort: z
				.preprocess((v: string) => (!v ? undefined : parseInt(v)), z.number().optional().nullable())
				.transform((v) => v?.toString() ?? '')
				.optional(),
			smtpUser: z.string().optional(),
			smtpPassword: z.string().optional(),
			smtpFrom: emailSchema().or(z.literal('')).optional(),
			smtpTls: z.enum(['none', 'starttls', 'tls']),
			smtpSkipCertVerify: z.boolean(),
			emailVerification: z.enum(['disabled', 'optional', 'required'])
		})
		.superRefine((data, ctx) => {
			if (smtpEnabled || enabling) {
				for (const field of requiredSmtpFields) {
					if (!data[field]) {
						ctx.addIssue({
							code: 'custom',
							path: [field],
							message: m.config_required_while_emails_on()
						});
					}
				}
			}

			// Requiring verification only protects accounts that have an email
			if (data.emailVerification === 'required' && !data.requireUserEmail) {
				ctx.addIssue({
					code: 'custom',
					path: ['emailVerification'],
					message: m.email_verification_required_needs_user_email()
				});
			}
		});

	// The config service loads a numeric port as a number, but validating turns it back into text, which would count as a change
	const formStore = createForm(
		formSchema,
		pickSchemaValues(formSchema, { ...appConfig, smtpPort: String(appConfig.smtpPort) })
	);
	const inputs = formStore.inputs;

	const verificationRequired = $derived($inputs.emailVerification.value === 'required');

	// Verification links go out by email, so verification can only be turned on while emails are on
	// A setting that is already on stays usable, so it can still be turned off
	const verificationLocked = $derived(!smtpEnabled && appConfig.emailVerification === 'disabled');

	trackFormChanges(() => formStore, callback);

	// Saving from the "send test email" prompt is outside the unsaved-changes bar, so it reports failures itself rather than letting them reach the bar
	async function saveForTestEmail() {
		const data = formStore.validate();
		if (!data) return false;
		try {
			await callback(data);
			formStore.commit(data);
			return true;
		} catch (e) {
			axiosErrorToast(e);
			return false;
		}
	}

	function onTestEmail() {
		if (!formStore.isDirty()) {
			sendTestEmail();
			return;
		}
		openConfirmDialog({
			title: m.save_changes_question(),
			message: m.you_have_to_save_the_changes_before_sending_a_test_email_do_you_want_to_save_now(),
			confirm: {
				label: m.save_and_send(),
				action: async () => {
					if (await saveForTestEmail()) sendTestEmail();
				}
			}
		});
	}

	async function onEnable() {
		enabling = true;
		const data = formStore.validate();
		enabling = false;
		if (!data) {
			await tick();
			document.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
			return;
		}
		openConfirmDialog({
			title: m.config_enable_emails_title({ host: data.smtpHost! }),
			message: m.config_enable_emails_message({ appName }),
			confirm: {
				label: m.config_enable_emails_confirm(),
				action: async () => {
					try {
						await callback({ ...data, smtpEnabled: true });
					} catch (e) {
						axiosErrorToast(e);
						return;
					}
					formStore.commit(data);
					smtpEnabled = true;
					toast.success(m.config_emails_enabled());
				}
			}
		});
	}

	// The features that only work by email are turned off in the same save, since the server refuses them while emails are off
	function onDisable() {
		const verificationOn = appConfig.emailVerification !== 'disabled';
		const loginCodesOn = appConfig.emailLoginCodes !== 'disabled';
		openConfirmDialog({
			title: m.config_disable_emails_title(),
			message: [
				m.config_disable_emails_message({ appName }),
				verificationOn ? m.config_disable_emails_turns_off_verification() : '',
				loginCodesOn ? m.config_disable_emails_turns_off_login_codes() : ''
			]
				.filter(Boolean)
				.join(' '),
			confirm: {
				label: m.config_disable_emails_confirm(),
				destructive: true,
				icon: BanIcon,
				action: async () => {
					await callback({
						smtpEnabled: false,
						...(verificationOn ? { emailVerification: 'disabled' as const } : {}),
						...(loginCodesOn ? { emailLoginCodes: 'disabled' as const } : {})
					});
					smtpEnabled = false;
					if (verificationOn) {
						formStore.setValue('emailVerification', 'disabled');
						formStore.commit({ emailVerification: 'disabled' });
					}
					toast.success(m.config_emails_disabled());
				}
			}
		});
	}

	async function sendTestEmail() {
		isSendingTestEmail = true;
		await appConfigService
			.sendTestEmail()
			.then(() => toast.success(m.test_email_sent_successfully()))
			.catch(() => toast.error(m.failed_to_send_test_email()))
			.finally(() => (isSendingTestEmail = false));
	}
</script>

{#snippet verificationError()}
	<span class="text-danger-fg flex items-start gap-1.5">
		<CircleAlertIcon class="mt-[3px] size-3 shrink-0" />
		{$inputs.emailVerification.error}
	</span>
{/snippet}

<div class="flex min-w-0 flex-col gap-4">
	<SettingsCard title={m.status()}>
		<div class="flex min-h-13 flex-wrap items-center gap-x-4 gap-y-3 py-3">
			<div class="flex min-w-0 flex-1 basis-64 flex-col gap-0.5" aria-live="polite">
				{#if smtpEnabled}
					<Badge variant="success">{m.on()}</Badge>
				{:else}
					<Badge variant="muted">{m.off()}</Badge>
				{/if}
			</div>
			<div class="flex flex-wrap items-center gap-2">
				{#if smtpEnabled}
					<!-- Sending changes nothing, so it stays available while the configuration is managed by environment variables -->
					<Button
						size="sm"
						variant="secondary"
						isLoading={isSendingTestEmail}
						onclick={onTestEmail}
					>
						<SendIcon />
						{m.send_test_email()}
					</Button>
					<Button
						size="sm"
						variant="ghost"
						disabled={$appConfigStore.uiConfigDisabled || envOverrides.has('smtpEnabled')}
						onclick={onDisable}
					>
						{m.config_disable_emails()}
					</Button>
				{:else}
					<Button
						size="sm"
						disabled={$appConfigStore.uiConfigDisabled || envOverrides.has('smtpEnabled')}
						onclick={onEnable}
					>
						{m.config_enable_emails()}
					</Button>
				{/if}
				{#if envOverrides.has('smtpEnabled')}
					<EnvOverrideLock />
				{/if}
			</div>
		</div>
	</SettingsCard>

	<SettingsCard title={m.config_email_addresses()}>
		<fieldset class="contents" disabled={$appConfigStore.uiConfigDisabled}>
			<SettingRow
				title={m.config_require_email()}
				description={m.config_require_email_description()}
				icon={AtSignIcon}
				envOverride={envOverrides.has('requireUserEmail')}
			>
				{#snippet control(props)}
					<Switch {...props} bind:checked={$inputs.requireUserEmail.value} />
				{/snippet}
			</SettingRow>
			<SettingRow
				title={m.email_verification()}
				description={$inputs.emailVerification.error ? verificationError : undefined}
				consequence={verificationRequired ? m.config_verification_required_note() : undefined}
				risk
				disabledReason={verificationLocked ? m.config_needs_emails() : undefined}
				icon={MailCheckIcon}
				envOverride={envOverrides.has('emailVerification')}
			>
				{#snippet control(props)}
					<OptionSelect
						{...props}
						aria-invalid={!!$inputs.emailVerification.error}
						disabled={verificationLocked}
						value={$inputs.emailVerification.value}
						options={emailVerificationOptions}
						onValueChange={(value) => {
							$inputs.emailVerification.value = value;
							// Addresses verified by default would let every new account skip the verification
							if (value === 'required') $inputs.emailsVerified.value = false;
						}}
					/>
				{/snippet}
			</SettingRow>
			<SettingRow
				title={m.config_treat_as_verified()}
				disabledReason={verificationRequired ? m.config_treat_as_verified_locked() : undefined}
				icon={BadgeCheckIcon}
				envOverride={envOverrides.has('emailsVerified')}
			>
				{#snippet control(props)}
					<Switch
						{...props}
						disabled={verificationRequired}
						bind:checked={$inputs.emailsVerified.value}
					/>
				{/snippet}
			</SettingRow>
		</fieldset>
	</SettingsCard>

	<SettingsCard title={m.config_mail_server()} description={m.config_mail_server_description()}>
		<fieldset class="contents" disabled={$appConfigStore.uiConfigDisabled}>
			<div class="flex flex-col gap-4 py-4 shadow-[inset_0_-1px_0_var(--border)]">
				<FormInput
					class="max-w-[400px]"
					inputClass="font-mono"
					label={m.config_smtp_host()}
					placeholder="smtp.example.com"
					envOverride={envOverrides.has('smtpHost')}
					bind:input={$inputs.smtpHost}
				/>
				<FormInput
					class="max-w-[400px]"
					inputClass="max-w-30"
					label={m.config_smtp_port()}
					type="number"
					envOverride={envOverrides.has('smtpPort')}
					bind:input={$inputs.smtpPort}
				/>
				<FormInput
					class="max-w-[400px]"
					inputClass="font-mono"
					label={m.username()}
					optional
					envOverride={envOverrides.has('smtpUser')}
					bind:input={$inputs.smtpUser}
				/>
				<FormInput
					class="max-w-[400px]"
					inputClass="font-mono"
					label={m.config_password()}
					optional
					type="password"
					envOverride={envOverrides.has('smtpPassword')}
					bind:input={$inputs.smtpPassword}
				/>
				<FormInput
					class="max-w-[400px]"
					inputClass="font-mono"
					label={m.config_from_address()}
					placeholder="id@example.com"
					envOverride={envOverrides.has('smtpFrom')}
					bind:input={$inputs.smtpFrom}
				/>
			</div>
			<SettingRow
				title={m.config_encryption()}
				icon={LockIcon}
				envOverride={envOverrides.has('smtpTls')}
			>
				{#snippet control(props)}
					<OptionSelect
						{...props}
						value={$inputs.smtpTls.value}
						options={tlsOptions}
						onValueChange={(v) => ($inputs.smtpTls.value = v)}
					/>
				{/snippet}
			</SettingRow>
			<SettingRow
				title={m.skip_certificate_verification()}
				description={m.config_self_signed_only()}
				icon={ShieldOffIcon}
				envOverride={envOverrides.has('smtpSkipCertVerify')}
			>
				{#snippet control(props)}
					<Switch {...props} bind:checked={$inputs.smtpSkipCertVerify.value} />
				{/snippet}
			</SettingRow>
		</fieldset>
	</SettingsCard>
</div>
