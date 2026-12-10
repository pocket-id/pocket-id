<script lang="ts">
	import { Toaster as Sonner, type ToasterProps as SonnerProps } from 'svelte-sonner';
	import CircleCheckIcon from '~icons/solar/check-circle-bold';
	import OctagonXIcon from '~icons/solar/close-circle-bold';
	import InfoIcon from '~icons/solar/info-circle-bold';
	import TriangleAlertIcon from '~icons/solar/danger-triangle-bold';

	let { ...restProps }: SonnerProps = $props();
</script>

<!-- svelte-sonner ships unlayered CSS, which beats layered Tailwind utilities, so overrides need the important modifier -->
<Sonner
	class="toaster group z-(--z-toast)! font-sans!"
	style="--normal-bg: var(--surface-raised); --normal-text: var(--fg); --normal-border: var(--border); --border-radius: var(--radius-md);"
	gap={8}
	toastOptions={{
		classes: {
			toast:
				'w-full! max-w-[calc(100vw-2rem)]! sm:w-(--toast-w)! gap-3! py-3! ps-3.5! pe-3! text-control! shadow-overlay! transition-[transform,opacity]! duration-(--dur-base)! ease-out! focus-visible:outline-2! focus-visible:-outline-offset-2! focus-visible:outline-ring! data-[swiping=true]:transition-none!',
			icon: 'm-0! size-4.5!',
			title: 'font-medium! leading-5!',
			description: 'text-caption! font-normal! text-fg-muted!',
			actionButton:
				'h-7! rounded-xs! border! border-border! bg-transparent! px-2.5! text-caption! font-semibold! text-fg! hover:bg-fill-hover!'
		}
	}}
	{...restProps}
>
	{#snippet loadingIcon()}
		<!-- Solar has no spinner -->
		<svg
			class="text-fg-muted size-4.5 animate-spin"
			viewBox="0 0 24 24"
			fill="none"
			aria-hidden="true"
		>
			<path
				d="M21 12a9 9 0 1 1-6.22-8.56"
				stroke="currentColor"
				stroke-width="2.5"
				stroke-linecap="round"
			/>
		</svg>
	{/snippet}
	{#snippet successIcon()}
		<CircleCheckIcon class="text-success-solid size-4.5" />
	{/snippet}
	{#snippet errorIcon()}
		<OctagonXIcon class="text-danger-solid size-4.5" />
	{/snippet}
	{#snippet infoIcon()}
		<InfoIcon class="text-fg-muted size-4.5" />
	{/snippet}
	{#snippet warningIcon()}
		<TriangleAlertIcon class="text-warning-solid size-4.5" />
	{/snippet}
</Sonner>
