<script lang="ts">
	import { appearance, previewClass } from '#lib/components/appearance/appearance.svelte.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { Button } from '@pocket-id/ui/button';
	import { cn } from '@pocket-id/ui/utils';
	import { Dialog, RadioGroup } from 'bits-ui';
	import { prefersReducedMotion } from 'svelte/motion';
	import { MediaQuery } from 'svelte/reactivity';
	import CloseIcon from '~icons/solar/close-linear';
	import EyeIcon from '~icons/solar/eye-bold';
	import MonitorIcon from '~icons/solar/monitor-linear';
	import PhoneIcon from '~icons/solar/smartphone-linear';
	import IconSwitch from './icon-switch.svelte';
	import PreviewModeSwitch from './preview-mode-switch.svelte';
	import SignInTestPhone from './sign-in-test-phone.svelte';
	import SignInTestScreens, { type Screen } from './sign-in-test-screens.svelte';

	let open = $state(false);
	let screen = $state<Screen>('sign-in');
	let device = $state<'desktop' | 'phone'>('desktop');

	// A phone already shows the phone layout, so it gets neither the switch nor a phone inside the phone
	const canSwitchDevice = new MediaQuery('(min-width: 640px)');
	const devices = [
		{ value: 'desktop', label: m.appearance_preview_desktop(), icon: MonitorIcon },
		{ value: 'phone', label: m.appearance_preview_phone(), icon: PhoneIcon }
	] as const;

	const stageClass = $derived(
		cn(
			previewClass(),
			appearance.value.animations && !prefersReducedMotion.current && 'allow-motion'
		)
	);

	const screens: { value: Screen; label: () => string }[] = [
		{ value: 'sign-in', label: m.sign_in },
		{ value: 'stay', label: m.auth_stay_signed_in },
		{ value: 'consent', label: m.auth_allow_access },
		{ value: 'success', label: m.auth_signed_in },
		{ value: 'failed', label: m.auth_sign_in_failed }
	];
</script>

<Dialog.Root bind:open onOpenChange={(isOpen) => isOpen && (screen = 'sign-in')}>
	<Dialog.Trigger>
		{#snippet child({ props })}
			<Button variant="secondary" class="self-start" {...props}>
				<EyeIcon />
				{m.appearance_test_sign_in()}
			</Button>
		{/snippet}
	</Dialog.Trigger>
	<Dialog.Portal>
		<Dialog.Content
			class="bg-surface text-fg fixed inset-0 z-(--z-overlay) flex flex-col outline-none"
		>
			<Dialog.Title class="sr-only">{m.appearance_test_sign_in()}</Dialog.Title>
			<Dialog.Description class="sr-only">
				{m.appearance_test_sign_in_description()}
			</Dialog.Description>
			<div
				class="border-border flex shrink-0 items-center gap-2 border-b px-3 pt-[calc(--spacing(2)+env(safe-area-inset-top))] pb-2"
			>
				<!-- The steps scroll sideways on phones, so the mode switch and the close button stay in reach -->
				<RadioGroup.Root
					aria-label={m.appearance_test_sign_in_step()}
					orientation="horizontal"
					class="flex min-w-0 flex-1 [scrollbar-width:none] gap-1 overflow-x-auto p-0.5"
					bind:value={() => screen, (v) => (screen = v as Screen)}
				>
					{#each screens as option (option.value)}
						<RadioGroup.Item
							value={option.value}
							class="text-control text-fg-muted hover:text-fg data-checked:bg-fill-selected data-checked:text-fg focus-visible:outline-ring h-8 shrink-0 rounded-full px-3 font-medium transition-colors duration-(--dur-fast) focus-visible:outline-2"
						>
							{option.label()}
						</RadioGroup.Item>
					{/each}
				</RadioGroup.Root>
				{#if canSwitchDevice.current}
					<IconSwitch
						label={m.appearance_preview_device()}
						options={devices}
						class="shrink-0"
						bind:value={device}
					/>
				{/if}
				<PreviewModeSwitch class="shrink-0" />
				<Dialog.Close>
					{#snippet child({ props })}
						<Button variant="ghost" size="icon-sm" aria-label={m.close()} {...props}>
							<CloseIcon />
						</Button>
					{/snippet}
				</Dialog.Close>
			</div>
			{#if device === 'phone' && canSwitchDevice.current}
				<SignInTestPhone bind:screen {stageClass} onescape={() => (open = false)} />
			{:else}
				<!-- The sign-in pages are fixed to the window, and layout containment fixes them to this stage below the bar instead -->
				<div class={cn(stageClass, 'relative min-h-0 flex-1 contain-layout')}>
					<SignInTestScreens bind:screen />
				</div>
			{/if}
		</Dialog.Content>
	</Dialog.Portal>
</Dialog.Root>
