<script lang="ts">
	import { invalidateAll } from '$app/navigation';
	import { page } from '$app/state';
	import { openConfirmDialog } from '#lib/components/confirm-dialog/index.ts';
	import CopyButton from '#lib/components/copy-button.svelte';
	import CopyRows from '#lib/components/copy-rows.svelte';
	import FormattedMessage from '#lib/components/formatted-message.svelte';
	import PageHeader from '#lib/components/page-header.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import WebAuthnService from '#lib/services/webauthn-service.ts';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import { axiosErrorToast } from '#lib/utils/error-util.ts';
	import { formatRelativeTime } from '#lib/utils/locale.util.ts';
	import { cssMs } from '#lib/utils/style.ts';
	import { Badge } from '@pocket-id/ui/badge';
	import { Button } from '@pocket-id/ui/button';
	import { onMount, untrack, type Snippet } from 'svelte';
	import { cubicOut } from 'svelte/easing';
	import { fade, fly } from 'svelte/transition';
	import { toast } from 'svelte-sonner';
	import ArrowLeftIcon from '~icons/solar/alt-arrow-left-linear';
	import ArrowRightIcon from '~icons/solar/alt-arrow-right-linear';
	import CheckIcon from '~icons/solar/check-linear';
	import WarningIcon from '~icons/solar/danger-triangle-bold-duotone';
	import LetterIcon from '~icons/solar/letter-bold';
	import TrashIcon from '~icons/solar/trash-bin-minimalistic-bold';
	import MoveStepper from './move-stepper.svelte';
	import RemainingUsers from './remaining-users.svelte';

	let { data } = $props();

	const webauthnService = new WebAuthnService();

	const migration = $derived(data.migration);
	const appName = $derived($appConfigStore.appName);

	// Expected to work until the check says otherwise, so the first step doesn't ask for attention for a moment on every visit
	let previousDomainWorks = $state(true);
	let finished = $state(false);

	// PREVIOUS_APP_URL is what starts and ends the move, and passkeys are left once it is gone again
	const phase = $derived(
		finished
			? 'finished'
			: migration.previousDomain
				? 'moving'
				: migration.outdatedPasskeys > 0
					? 'cleanup'
					: 'planning'
	);

	const steps = $derived.by(() => {
		const moving = phase === 'moving';
		const reached = phase !== 'planning';
		const state = (done: boolean, attention = false) =>
			done || finished ? ('done' as const) : attention ? ('attention' as const) : ('todo' as const);
		return [
			{
				label: m.config_address(),
				state: state(reached && previousDomainWorks, reached)
			},
			{
				label: m.domain_move_step_apps(),
				state: state(reached && (!moving || migration.appsUpdated))
			},
			{
				label: m.passkeys(),
				state: state(reached && migration.usersRemaining === 0, phase === 'cleanup')
			},
			{ label: m.domain_move_step_finish(), state: state(false) }
		];
	});

	// The page opens at the first step that is left, and from there only the admin moves on
	let selected = $state(untrack(() => steps.findIndex((step) => step.state !== 'done')));
	let direction = 1;

	function select(step: number) {
		direction = step > selected ? 1 : -1;
		selected = step;
	}

	// A step slides in from the side the admin moves to, which is the other one in right-to-left languages
	const slide = () => direction * (document.documentElement.dir === 'rtl' ? -24 : 24);

	// The steps differ in height, so the height is animated to let the buttons below glide to their place
	let height = $state<number>();

	function measure(node: HTMLElement) {
		// A step that leaves is still there until it has faded out, and must not decide the height anymore
		const observer = new ResizeObserver(() => {
			if (!node.classList.contains('absolute')) height = node.offsetHeight;
		});
		observer.observe(node);
		return () => observer.disconnect();
	}

	const variables = $derived(
		`APP_URL=https://new.example.com\nPREVIOUS_APP_URL=https://${page.url.hostname}`
	);
	const relatedOriginsUrl = $derived(`https://${migration.previousDomain}/.well-known/webauthn`);

	// Browsers only accept old passkeys at the new address if the old one allows it in this document
	async function checkPreviousDomain() {
		try {
			const response = await fetch(relatedOriginsUrl, { cache: 'no-store' });
			const { origins } = await response.json();
			// Browsers compare origins, so an address that spells out the default port counts too
			previousDomainWorks =
				response.ok &&
				Array.isArray(origins) &&
				origins.some(
					(origin) => URL.canParse(origin) && new URL(origin).origin === page.url.origin
				);
		} catch {
			previousDomainWorks = false;
		}
	}

	onMount(async () => {
		if (!migration.previousDomain) return;
		await checkPreviousDomain();
		if (!previousDomainWorks) select(0);
	});

	async function next() {
		const step = selected;
		// Moving on from the apps is how the admin says that they are done with them
		if (step === 1 && phase === 'moving' && !migration.appsUpdated) {
			try {
				await webauthnService.markAppsUpdated();
				await invalidateAll();
			} catch (e) {
				axiosErrorToast(e);
				return;
			}
		}
		// The admin may have opened another step while the apps were saved
		if (selected === step) select(step + 1);
	}

	function remind() {
		openConfirmDialog({
			title: m.domain_move_remind_question(),
			message: m.domain_move_remind_consequence({ count: migration.usersRemindable }),
			confirm: {
				label: m.domain_move_remind(),
				action: async () => {
					try {
						await webauthnService.remindRemainingUsers();
						toast.success(m.domain_move_reminded());
						await invalidateAll();
					} catch (e) {
						axiosErrorToast(e);
					}
				}
			}
		});
	}

	function deleteOutdatedPasskeys() {
		openConfirmDialog({
			title: m.domain_move_delete_question(),
			message: m.domain_move_delete_consequence({ count: migration.usersRemaining }),
			confirm: {
				label: m.domain_move_delete(),
				destructive: true,
				action: async () => {
					try {
						await webauthnService.deleteOutdatedPasskeys();
						finished = true;
					} catch (e) {
						axiosErrorToast(e);
					}
				}
			}
		});
	}
</script>

{#snippet heading(title: string, description?: string, action?: Snippet, note?: string)}
	<div class="flex w-full flex-wrap items-start gap-x-6 gap-y-3">
		<div class="flex min-w-0 flex-1 basis-72 flex-col gap-1">
			<h2 class="text-title">{title}</h2>
			{#if description}
				<p class="text-body text-fg-muted max-w-[68ch]">{description}</p>
			{/if}
			{#if note}
				<p class="text-caption text-fg-muted">{note}</p>
			{/if}
		</div>
		{@render action?.()}
	</div>
{/snippet}

{#snippet address()}
	{#if phase === 'planning'}
		{@render heading(m.domain_move_address(), m.domain_move_address_instructions({ appName }))}
		<div class="bg-surface-sunken flex w-full items-start rounded-lg border py-2 ps-4 pe-2">
			<pre class="text-mono-s min-w-0 flex-1 py-1 font-mono break-all whitespace-pre-wrap">{
				variables
			}</pre>
			<CopyButton value={variables} label={m.domain_move_copy_variables()} />
		</div>
		<p class="text-body text-fg-muted">{m.domain_move_address_next()}</p>
	{:else if phase === 'moving'}
		{@render heading(
			m.domain_move_address(),
			m.domain_move_address_done({ domain: migration.previousDomain!, appName })
		)}
		<ul class="flex w-full flex-col divide-y rounded-lg border">
			<li class="flex min-h-(--row) items-center justify-between gap-3 px-4 py-2">
				<span class="text-control font-medium wrap-anywhere">{page.url.hostname}</span>
				<Badge variant="success">{m.domain_move_address_in_use()}</Badge>
			</li>
			<li class="flex min-h-(--row) items-center justify-between gap-3 px-4 py-2">
				<span class="text-control font-medium wrap-anywhere">{migration.previousDomain}</span>
				<Badge variant={previousDomainWorks ? 'success' : 'warning'}>
					{previousDomainWorks ? m.domain_move_address_leads_here() : m.domain_move_unreachable()}
				</Badge>
			</li>
		</ul>
		{#if !previousDomainWorks}
			<p class="text-body max-w-[68ch] wrap-anywhere [&_b]:font-medium">
				<FormattedMessage
					message={m.domain_move_unreachable_description}
					inputs={{ url: relatedOriginsUrl, appName }}
				/>
			</p>
			<Button variant="secondary" size="sm" usePromiseLoading onclick={checkPreviousDomain}>
				{m.domain_move_check_again()}
			</Button>
		{/if}
	{:else}
		{@render heading(
			m.domain_move_address(),
			m.domain_move_address_finished({ domain: page.url.hostname, appName })
		)}
	{/if}
{/snippet}

{#snippet viewClients()}
	<Button variant="secondary" size="sm" href="/settings/admin/clients">
		{m.domain_move_view_clients()}
	</Button>
{/snippet}

{#snippet apps()}
	{@render heading(m.domain_move_apps(), m.domain_move_apps_instructions(), viewClients)}
	<div class="w-full">
		<CopyRows
			rows={[
				{
					label: m.discovery_url(),
					value: `${page.url.origin}/.well-known/openid-configuration`,
					copyLabel: m.copy_discovery_url()
				},
				{ label: m.issuer(), value: page.url.origin, copyLabel: m.copy_issuer_url() }
			]}
		/>
	</div>
{/snippet}

{#snippet reminder()}
	<!-- After the move the link in the reminder no longer helps -->
	{#if phase === 'moving' && migration.usersRemaining > 0 && $appConfigStore.smtpEnabled}
		<Button
			variant="secondary"
			size="sm"
			disabled={migration.usersRemindable === 0}
			onclick={remind}
		>
			<LetterIcon />
			{m.domain_move_remind()}
		</Button>
	{/if}
{/snippet}

{#snippet passkeys()}
	{@render heading(
		m.domain_move_passkeys(),
		migration.usersRemaining === 0
			? m.domain_move_passkeys_done()
			: phase === 'moving'
				? m.domain_move_passkeys_description({
						done: migration.usersAffected - migration.usersRemaining,
						total: migration.usersAffected
					})
				: m.domain_move_passkeys_left({ count: migration.usersRemaining }),
		reminder,
		migration.remindedAt &&
			m.domain_move_reminded_at({ when: formatRelativeTime(migration.remindedAt) })
	)}
	{#if migration.usersRemaining > 0}
		<RemainingUsers label={m.domain_move_users_remaining()} count={migration.usersRemaining} />
	{/if}
{/snippet}

{#snippet finish()}
	{@render heading(m.domain_move_finish())}
	<p class="text-body text-fg-muted -mt-4 max-w-[68ch] [&_b]:font-medium">
		{#if phase === 'cleanup'}
			<FormattedMessage
				message={m.domain_move_outdated}
				inputs={{ count: migration.outdatedPasskeys }}
			/>
		{:else}
			<FormattedMessage message={m.domain_move_finish_instructions} inputs={{ appName }} />
		{/if}
	</p>
	{#if phase === 'moving' && migration.usersRemaining > 0}
		<p class="text-body flex max-w-[68ch] items-start gap-2">
			<WarningIcon class="text-warning-solid mt-0.5 size-4.5 shrink-0" />
			{m.domain_move_finish_early({ count: migration.usersRemaining })}
		</p>
	{/if}
{/snippet}

{#snippet done()}
	<span class="bg-success-soft text-success-fg grid size-10 place-items-center rounded-full">
		<CheckIcon class="size-5" />
	</span>
	{@render heading(m.domain_move_finished(), m.domain_move_finished_description())}
{/snippet}

<svelte:head>
	<title>{m.domain_move_title()}</title>
</svelte:head>

<div class="flex flex-col gap-8">
	<PageHeader
		title={m.domain_move_title()}
		description={
			migration.previousDomain
				? m.domain_move_from_to({
						previousDomain: migration.previousDomain,
						domain: page.url.hostname
					})
				: m.domain_move_intro()
		}
		breadcrumbs={[
			{ label: m.administration() },
			{ label: m.configuration(), href: '/settings/admin/application-configuration/general' }
		]}
	/>

	<MoveStepper
		{steps}
		{selected}
		locked={phase === 'planning' || phase === 'finished'}
		onSelect={select}
	/>

	<!-- The padding leaves room for the focus ring of a button at the lower edge, which the clipping would cut off -->
	<div class="-mb-1 overflow-y-clip pb-1">
		<div
			class="relative transition-[height] duration-(--dur-slow) ease-(--ease-in-out)"
			style:height={height === undefined ? undefined : `${height}px`}
		>
			{#key finished || selected}
				<!-- The step that leaves is taken out of the flow, so the height already follows the one that comes in -->
				<div
					{@attach measure}
					class="flex flex-col items-start gap-5"
					in:fly={{
						x: slide(),
						duration: cssMs('--dur-slow'),
						delay: cssMs('--dur-fast'),
						easing: cubicOut
					}}
					out:fly={{ x: -slide(), duration: cssMs('--dur-base'), easing: cubicOut }}
					onoutrostart={(e) => e.currentTarget.classList.add('absolute', 'inset-x-0', 'top-0')}
				>
					{@render (finished ? done : [address, apps, passkeys, finish][selected])()}
				</div>
			{/key}
		</div>
	</div>

	{#if !finished}
		<div class="flex items-center border-t pt-5" out:fade={{ duration: cssMs('--dur-base') }}>
			{#if selected > 0}
				<div transition:fade={{ duration: cssMs('--dur-base') }}>
					<Button variant="ghost" size="sm" onclick={() => select(selected - 1)}>
						<ArrowLeftIcon class="rtl:-scale-x-100" />
						{m.back()}
					</Button>
				</div>
			{/if}
			<div class="ms-auto">
				{#if selected < steps.length - 1}
					<Button size="sm" disabled={phase === 'planning'} usePromiseLoading onclick={next}>
						{m.auth_continue()}
						<ArrowRightIcon class="rtl:-scale-x-100" />
					</Button>
				{:else if phase === 'cleanup'}
					<Button size="sm" onclick={deleteOutdatedPasskeys}>
						<TrashIcon />
						{m.domain_move_delete()}
					</Button>
				{/if}
			</div>
		</div>
	{/if}
</div>
