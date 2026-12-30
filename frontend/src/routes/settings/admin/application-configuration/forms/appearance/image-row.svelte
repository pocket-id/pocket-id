<script lang="ts">
	import { appearance, brandImages } from '#lib/components/appearance/appearance.svelte.ts';
	import EnvOverrideLock from '#lib/components/env-override-lock.svelte';
	import Logo from '#lib/components/logo.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import * as DropdownMenu from '@pocket-id/ui/dropdown-menu';
	import { cn } from '@pocket-id/ui/utils';
	import GalleryIcon from '~icons/solar/gallery-bold-duotone';
	import DotsIcon from '~icons/solar/menu-dots-bold';
	import RestartIcon from '~icons/solar/restart-bold';
	import TrashIcon from '~icons/solar/trash-bin-minimalistic-bold';
	import UploadIcon from '~icons/solar/upload-minimalistic-bold';
	import UserIcon from '~icons/solar/user-bold-duotone';

	let { image, disabled = false }: { image: (typeof brandImages)[number]; disabled?: boolean } =
		$props();

	let input = $state<HTMLInputElement>();
	let failed = $state<string | null>(null);
	// The width of a pending upload that is too narrow, so its warning can name it
	let width = $state<number | null>(null);

	const url = $derived(appearance.imageUrl(image.key));
	const pending = $derived(appearance.images[image.key]);
	const setByEnv = $derived(image.envVariable in appearance.envFiles);

	function onFileChange(e: Event & { currentTarget: HTMLInputElement }) {
		const file = e.currentTarget.files?.[0];
		e.currentTarget.value = '';
		if (file) appearance.setImage(image.key, file);
	}

	// The size hint only shows when an uploaded file is too narrow, SVGs scale so they never are
	function onLoad(e: Event) {
		const natural = (e.currentTarget as HTMLImageElement).naturalWidth;
		width =
			pending && image.minWidth && pending.type !== 'image/svg+xml' && natural < image.minWidth
				? natural
				: null;
	}
</script>

<div
	class="flex min-w-0 items-center gap-4 py-3 shadow-[inset_0_-1px_0_var(--border)] last:shadow-none"
>
	<div
		title={image.spec()}
		class={cn(
			'border-border grid aspect-[4/3] w-20 shrink-0 place-items-center overflow-hidden rounded-md border',
			image.well === 'dark' ? 'bg-well-dark' : 'bg-well-light'
		)}
	>
		{#if url && failed !== url}
			<img
				src={url}
				alt=""
				onload={onLoad}
				onerror={() => (failed = url)}
				class={cn(
					image.variant === 'background'
						? 'size-full object-cover'
						: image.variant === 'avatar'
							? 'size-9 rounded-full object-cover'
							: 'max-h-8 max-w-[60%] object-contain'
				)}
			/>
		{:else if image.key === 'logoLight' || image.key === 'logoDark'}
			<Logo
				defaultOnly
				animate={false}
				colorScheme={image.key === 'logoDark' ? 'dark' : 'light'}
				class="size-8"
			/>
		{:else if image.variant === 'avatar'}
			<span class="bg-fill-muted text-fg-muted grid size-9 place-items-center rounded-full">
				<UserIcon class="size-4" />
			</span>
		{:else}
			<GalleryIcon class="text-fg-subtle size-6" />
		{/if}
	</div>

	<div class="flex min-w-0 flex-1 flex-col gap-0.5">
		<span class="text-control text-fg font-medium">{image.title()}</span>
		<span class="text-caption text-fg-muted">{image.description()}</span>
		{#if width !== null}
			<span class="text-caption text-warning-fg">{m.config_image_too_small({ width })}</span>
		{/if}
	</div>

	<div class="flex shrink-0 items-center gap-2">
		{#if pending !== undefined}
			<span class="text-caption text-fg-muted">
				{pending
					? m.appearance_image_new()
					: image.canReset
						? m.appearance_image_default()
						: m.appearance_image_removed()}
			</span>
		{/if}
		{#if setByEnv}
			<span class="grid size-7 place-items-center"><EnvOverrideLock /></span>
		{:else}
			<DropdownMenu.Root>
				<DropdownMenu.Trigger
					{disabled}
					aria-label={m.appearance_change_image({ name: image.name() })}
					class="text-fg-muted hover:text-fg hover:bg-fill-hover focus-visible:outline-ring grid size-7 place-items-center rounded-sm transition-colors focus-visible:outline-2 disabled:pointer-events-none disabled:opacity-45"
				>
					<DotsIcon class="size-4" />
				</DropdownMenu.Trigger>
				<DropdownMenu.Content align="end">
					<DropdownMenu.Item onSelect={() => input?.click()}>
						<UploadIcon />
						{m.upload()}
					</DropdownMenu.Item>
					{#if image.canReset && pending !== null}
						<DropdownMenu.Item onSelect={() => appearance.setImage(image.key, null)}>
							<RestartIcon />
							{m.reset_to_default()}
						</DropdownMenu.Item>
					{/if}
					{#if image.canRemove && pending !== null}
						<DropdownMenu.Item onSelect={() => appearance.setImage(image.key, null)}>
							<TrashIcon />
							{m.config_remove()}
						</DropdownMenu.Item>
					{/if}
					{#if pending !== undefined}
						<DropdownMenu.Item onSelect={() => appearance.setImage(image.key, undefined)}>
							<RestartIcon />
							{m.undo()}
						</DropdownMenu.Item>
					{/if}
				</DropdownMenu.Content>
			</DropdownMenu.Root>
		{/if}
		<input
			bind:this={input}
			type="file"
			aria-label={m.appearance_replace_image({ name: image.name() })}
			class="hidden"
			accept={image.accept}
			onchange={onFileChange}
		/>
	</div>
</div>
