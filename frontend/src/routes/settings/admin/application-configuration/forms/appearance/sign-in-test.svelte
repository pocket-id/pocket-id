<script lang="ts">
	import { appearance, previewClass } from '#lib/components/appearance/appearance.svelte.ts';
	import { m } from '#lib/paraglide/messages.js';
	import { Button } from '@pocket-id/ui/button';
	import { cn } from '@pocket-id/ui/utils';
	import { Dialog, RadioGroup } from 'bits-ui';
	import { prefersReducedMotion } from 'svelte/motion';
	import CloseIcon from '~icons/solar/close-linear';
	import EyeIcon from '~icons/solar/eye-bold';
	import PreviewModeSwitch from './preview-mode-switch.svelte';
	import SignInTestScreens, { type Screen } from './sign-in-test-screens.svelte';

	let open = $state(false);
	let screen = $state<Screen>('sign-in');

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
				<PreviewModeSwitch class="shrink-0" />
				<Dialog.Close>
					{#snippet child({ props })}
						<Button variant="ghost" size="icon-sm" aria-label={m.close()} {...props}>
							<CloseIcon />
						</Button>
					{/snippet}
				</Dialog.Close>
			</div>
			<!-- The sign-in pages are fixed to the window, and layout containment fixes them to this stage below the bar instead -->
			<div
				class={cn(
					previewClass(),
					'relative min-h-0 flex-1 contain-layout',
					appearance.value.animations && !prefersReducedMotion.current && 'allow-motion'
				)}
			>
				<SignInTestScreens bind:screen />
			</div>
		</Dialog.Content>
	</Dialog.Portal>
</Dialog.Root>
