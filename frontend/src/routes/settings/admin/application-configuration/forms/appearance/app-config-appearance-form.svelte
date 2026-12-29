<script lang="ts">
	import AttentionBanner from '#lib/components/attention-banner.svelte';
	import AuthorizeTiles from '#lib/components/auth/authorize-tiles.svelte';
	import EnvOverrideLock from '#lib/components/env-override-lock.svelte';
	import AppearancePreview from '#lib/components/appearance/appearance-preview.svelte';
	import {
		appearance,
		trackAppearance,
		defaultAppearance,
		textSizes,
		fonts,
		layouts,
		radii,
		signInLayouts,
		type Font,
		type Layout,
		type SignInLayout
	} from '#lib/components/appearance/appearance.svelte.ts';
	import { m } from '#lib/paraglide/messages.js';
	import appConfigStore from '#lib/stores/application-configuration-store.ts';
	import type { AllAppConfig } from '#lib/types/application-configuration.type.ts';
	import { deepEqual } from '#lib/utils/form-util.ts';
	import { Badge } from '@pocket-id/ui/badge';
	import { Button } from '@pocket-id/ui/button';
	import { Checkbox } from '@pocket-id/ui/checkbox';
	import { Input } from '@pocket-id/ui/input';
	import { Switch } from '@pocket-id/ui/switch';
	import { cn } from '@pocket-id/ui/utils';
	import { RadioGroup } from 'bits-ui';
	import { toast } from 'svelte-sonner';
	import { prefersReducedMotion } from 'svelte/motion';
	import CheckIcon from '~icons/solar/check-circle-linear';
	import LockIcon from '~icons/solar/lock-keyhole-minimalistic-bold-duotone';
	import RestartIcon from '~icons/solar/restart-bold';
	import UploadIcon from '~icons/solar/upload-minimalistic-bold';
	import ImageSections from './image-sections.svelte';
	import PreviewFigure from './preview-figure.svelte';
	import PreviewSection, { tileClass } from './preview-section.svelte';
	import SurfacesSection from './surfaces-section.svelte';

	let {
		envOverrides,
		envFiles,
		callback
	}: {
		envOverrides: Set<keyof AllAppConfig>;
		envFiles: Record<string, string>;
		callback: (appConfig: Partial<AllAppConfig>) => Promise<void>;
	} = $props();

	// While the environment holds the appearance, the options stay usable so an admin can try them in the previews and copy the result into APPEARANCE
	const locked = $appConfigStore.uiConfigDisabled || envOverrides.has('appearance');
	trackAppearance(callback, envFiles, locked);

	const uid = $props.id();

	const customFont = $derived(appearance.customFont);
	const isDefault = $derived(deepEqual(appearance.value, defaultAppearance));
	// FONT_PATH makes titles use its font, so it's the only one on offer
	const shownFonts = $derived(
		envFiles.FONT_PATH
			? fonts.filter((f) => f.value === 'custom')
			: customFont
				? fonts
				: fonts.filter((f) => f.value !== 'custom')
	);

	// The draft only declares the custom font while it uses it, so the custom tile keeps the font loaded on its own
	$effect(() => {
		if (!customFont) return;
		const face = new FontFace('Uploaded Font', `url("${customFont.url}")`);
		document.fonts.add(face);
		return () => document.fonts.delete(face);
	});

	// The preview follows the draft rather than the saved appearance, unless the system asks for less motion
	const previewMotion = $derived(appearance.value.animations && !prefersReducedMotion.current);

	// The preview signs in over and over, so the tiles keep merging and coming apart
	let previewAuthorized = $state(false);
	$effect(() => {
		const timer = setTimeout(
			() => (previewAuthorized = !previewAuthorized),
			previewAuthorized ? 2400 : 1600
		);
		return () => clearTimeout(timer);
	});

	function uploadFont(e: Event & { currentTarget: HTMLInputElement }) {
		const file = e.currentTarget.files?.[0];
		e.currentTarget.value = '';
		if (file) appearance.uploadFont(file);
	}

	async function copyValue() {
		await navigator.clipboard.writeText(JSON.stringify(appearance.value));
		toast.success(m.appearance_value_copied());
	}

	const fontFamily = (value: Font['kind']) =>
		value === 'custom'
			? "'Uploaded Font', 'Young Serif', serif"
			: fonts.find((f) => f.value === value)!.family;
</script>

<div class="flex w-full flex-col">
	{#if locked}
		<div class="mb-6">
			<AttentionBanner
				items={[
					{
						tone: 'info',
						title: m.appearance_preview_only(),
						description: m.appearance_preview_only_description(),
						icon: LockIcon,
						docsHref:
							'https://pocket-id.org/docs/configuration/environment-variables#overriding-the-ui-configuration',
						action: { label: m.appearance_copy_value(), run: copyValue }
					}
				]}
			/>
		</div>
	{/if}
	<!-- Layout and Colors share one preview, which stays beside both while they scroll past -->
	<!-- On phones it sits between them, on desktop it spans both rows of the second column -->
	<!-- The tab row above already divides, so the first section starts without a hairline or top padding -->
	<div class="grid gap-x-14 lg:grid-cols-[minmax(0,9fr)_minmax(0,11fr)]">
		<PreviewSection
			title={m.appearance_layout()}
			class="pt-0 shadow-none lg:col-start-1 lg:row-start-1"
		>
			<RadioGroup.Root
				aria-label={m.appearance_layout()}
				class="flex flex-col gap-2"
				bind:value={() => appearance.value.layout, (v) => appearance.setLayout(v as Layout)}
			>
				{#each layouts as layout (layout.value)}
					<!-- The name alone labels the option, so the description is read as its description -->
					<RadioGroup.Item
						value={layout.value}
						aria-labelledby="{uid}-{layout.value}"
						aria-describedby="{uid}-{layout.value}-description"
						class={cn(tileClass, 'flex items-center gap-4 p-2.5 pe-4')}
					>
						{#snippet children({ checked })}
							<AppearancePreview layout={layout.value} class="w-24 shrink-0" />
							<span class="flex min-w-0 flex-1 flex-col">
								<span id="{uid}-{layout.value}" class="text-control font-medium">
									{layout.label()}
								</span>
								<span id="{uid}-{layout.value}-description" class="text-caption text-fg-muted">
									{layout.description()}
								</span>
							</span>
							{@render check(checked)}
						{/snippet}
					</RadioGroup.Item>
				{/each}
			</RadioGroup.Root>
		</PreviewSection>

		<!-- The reset sits on the row of the Layout heading, so the preview below it starts level with the layout cards -->
		<div class="flex flex-col gap-7 lg:col-start-2 lg:row-span-2 lg:row-start-1 lg:mb-12">
			<div class="flex justify-end">
				<Button
					variant="ghost"
					size="sm"
					disabled={isDefault}
					onclick={() => (appearance.value = structuredClone(defaultAppearance))}
				>
					<RestartIcon />
					{m.reset_to_default()}
				</Button>
			</div>
			<PreviewFigure class="self-stretch" stageClass="min-h-0 p-0 sm:p-0">
				<AppearancePreview flush />
			</PreviewFigure>
		</div>

		<SurfacesSection class="max-lg:shadow-none lg:col-start-1 lg:row-start-2" />
	</div>

	<PreviewSection title={m.appearance_sign_in_layout()} preview={signInPreview}>
		<RadioGroup.Root
			aria-label={m.appearance_sign_in_layout()}
			class="flex flex-col gap-2"
			disabled={appearance.value.loginWidget}
			bind:value={
				() => appearance.value.signInLayout,
				(v) => (appearance.value.signInLayout = v as SignInLayout)
			}
		>
			{#each signInLayouts as layout (layout.value)}
				<RadioGroup.Item
					value={layout.value}
					aria-labelledby="{uid}-signin-{layout.value}"
					aria-describedby="{uid}-signin-{layout.value}-description"
					class={cn(tileClass, 'flex items-center gap-4 p-2.5 pe-4')}
				>
					{#snippet children({ checked })}
						<AppearancePreview
							screen="signin"
							signInLayout={layout.value}
							loginWidget={false}
							class="w-24 shrink-0"
						/>
						<span class="flex min-w-0 flex-1 flex-col">
							<span id="{uid}-signin-{layout.value}" class="text-control font-medium">
								{layout.label()}
							</span>
							<span id="{uid}-signin-{layout.value}-description" class="text-caption text-fg-muted">
								{layout.description()}
							</span>
						</span>
						{@render check(checked)}
					{/snippet}
				</RadioGroup.Item>
			{/each}
		</RadioGroup.Root>
		<div class="flex items-start gap-3">
			<Checkbox
				id="{uid}-login-widget"
				class="mt-0.5"
				aria-describedby="{uid}-login-widget-description"
				bind:checked={appearance.value.loginWidget}
			/>
			<div class="flex min-w-0 flex-col">
				<label for="{uid}-login-widget" class="text-control text-fg cursor-pointer font-medium">
					{m.appearance_login_widget()}
				</label>
				<p id="{uid}-login-widget-description" class="text-caption text-fg-muted">
					{m.appearance_login_widget_description()}
				</p>
			</div>
		</div>
	</PreviewSection>

	<PreviewSection title={m.appearance_typography()} preview={typePreview}>
		<div class="flex flex-col gap-3">
			<p id="{uid}-font" class="text-control text-fg flex items-center gap-1 font-medium">
				{m.appearance_title_font()}
				{#if envFiles.FONT_PATH}
					<EnvOverrideLock />
				{/if}
			</p>
			<!-- The upload card always takes the last column, so every card is as wide as the ones below -->
			<div class="grid grid-cols-3 gap-2">
				<RadioGroup.Root
					aria-labelledby="{uid}-font"
					orientation="horizontal"
					class={cn('grid gap-2', shownFonts.length > 1 ? 'col-span-2 grid-cols-2' : 'grid-cols-1')}
					disabled={!!envFiles.FONT_PATH}
					bind:value={
						() => appearance.value.font.kind, (kind) => appearance.setFont(kind as Font['kind'])
					}
				>
					{#each shownFonts as option (option.value)}
						<RadioGroup.Item
							value={option.value}
							class={cn(tileClass, 'flex h-28 flex-col justify-between p-3.5')}
						>
							{#snippet children({ checked })}
								<span class="text-[34px] leading-none" style:font-family={fontFamily(option.value)}>
									Aa
								</span>
								{const name = $derived(option.label ?? customFont?.name)}
								<span class="text-caption text-fg-muted w-full truncate" title={name}>{name}</span>
								{@render check(checked, 'absolute top-3 end-3')}
							{/snippet}
						</RadioGroup.Item>
					{/each}
				</RadioGroup.Root>
				<!-- A font set by FONT_PATH can't be replaced by an upload -->
				<!-- While the appearance is locked only FONT_PATH can set a font, so the upload stays visible but disabled -->
				{#if !envFiles.FONT_PATH}
					<label
						class={cn(
							'border-border text-fg-muted has-focus-visible:outline-ring flex h-28 flex-col justify-between rounded-md border border-dashed p-3.5 transition-colors duration-(--dur-fast) has-focus-visible:outline-2 has-focus-visible:outline-offset-2',
							locked
								? 'cursor-not-allowed opacity-45'
								: 'hover:text-fg hover:bg-fill-row-hover cursor-pointer'
						)}
					>
						<input
							type="file"
							class="sr-only"
							disabled={locked}
							accept=".woff2,.woff,.ttf,.otf"
							onchange={uploadFont}
						/>
						<UploadIcon class="size-5" />
						<span class="text-caption text-fg font-medium">
							{customFont ? m.appearance_upload_another_font() : m.appearance_upload_font()}
						</span>
					</label>
				{/if}
			</div>
		</div>

		<div class="flex flex-col gap-3">
			<p id="{uid}-size" class="text-control text-fg font-medium">{m.appearance_text_size()}</p>
			<RadioGroup.Root
				aria-labelledby="{uid}-size"
				orientation="horizontal"
				class="grid grid-cols-3 gap-2"
				bind:value={
					() => String(appearance.value.textSize), (v) => (appearance.value.textSize = Number(v))
				}
			>
				{#each textSizes as size (size.value)}
					<RadioGroup.Item
						value={String(size.value)}
						class={cn(tileClass, 'flex flex-col items-start gap-3 p-3.5')}
					>
						{#snippet children({ checked })}
							<span
								aria-hidden="true"
								class="flex h-6 items-end leading-none"
								style:font-size="{size.value + 6}px"
							>
								Aa
							</span>
							<span class="text-control font-medium">{size.label()}</span>
							{@render check(checked, 'absolute top-3 end-3')}
						{/snippet}
					</RadioGroup.Item>
				{/each}
			</RadioGroup.Root>
		</div>
	</PreviewSection>

	<PreviewSection title={m.appearance_corner_radius()} preview={radiusPreview}>
		<RadioGroup.Root
			aria-label={m.appearance_corner_radius()}
			orientation="horizontal"
			class="grid grid-cols-3 gap-2"
			bind:value={
				() => String(appearance.value.radius), (v) => (appearance.value.radius = Number(v))
			}
		>
			<!-- The tiles take the text size tiles' shape and wrap onto a second row, so each has room for its check -->
			{#each radii as option (option.value)}
				<RadioGroup.Item
					value={String(option.value)}
					class={cn(tileClass, 'flex flex-col items-start gap-3 p-3.5')}
				>
					{#snippet children({ checked })}
						<span
							aria-hidden="true"
							class="border-fg size-6 border-s-2 border-t-2"
							style:border-top-left-radius="{option.value * 12}px"
						></span>
						<span class="text-control font-medium">{option.label()}</span>
						{@render check(checked, 'absolute top-3 end-3')}
					{/snippet}
				</RadioGroup.Item>
			{/each}
		</RadioGroup.Root>
	</PreviewSection>

	<PreviewSection title={m.appearance_animations()} preview={motionPreview}>
		<RadioGroup.Root
			aria-label={m.appearance_animations()}
			orientation="horizontal"
			class="grid grid-cols-3 gap-2"
			bind:value={
				() => String(appearance.value.animations),
				(v) => (appearance.value.animations = v === 'true')
			}
		>
			{#each [{ value: true, label: m.on() }, { value: false, label: m.off() }] as option (option.value)}
				<RadioGroup.Item
					value={String(option.value)}
					class={cn(tileClass, 'flex flex-col items-start gap-3 p-3.5')}
				>
					{#snippet children({ checked })}
						<!-- A dot with a fading trail for motion, a dot alone for none -->
						<span aria-hidden="true" class="flex h-6 items-center gap-1">
							{#if option.value}
								<span class="bg-fg size-1.5 rounded-full opacity-20"></span>
								<span class="bg-fg size-2 rounded-full opacity-45"></span>
							{/if}
							<span class="bg-fg size-3 rounded-full"></span>
						</span>
						<span class="text-control font-medium">{option.label}</span>
						{@render check(checked, 'absolute top-3 end-3')}
					{/snippet}
				</RadioGroup.Item>
			{/each}
		</RadioGroup.Root>
	</PreviewSection>

	<ImageSections />
</div>

<!-- Every tile marks its choice with the same check, beside a row's text or in a tile's corner -->
{#snippet check(checked: boolean, className?: string)}
	<CheckIcon
		class={cn(
			'text-primary-control size-5 shrink-0 transition-opacity',
			!checked && 'opacity-0',
			className
		)}
	/>
{/snippet}

{#snippet typePreview()}
	<div
		class="bg-surface border-border w-full max-w-md rounded-xl border p-6 shadow-[0_1px_2px_rgb(0_0_0/0.04)]"
	>
		<h3 class="font-display text-display-m text-fg">{m.appearance_sample_sign_in_methods()}</h3>
		<p class="text-body text-fg-muted mt-2">{m.appearance_sample_sign_in_methods_description()}</p>
		<div class="mt-4 flex flex-col">
			{#each [{ title: m.passkeys(), text: m.appearance_sample_passkeys_status() }, { title: m.appearance_sample_login_codes(), text: m.appearance_sample_login_codes_description() }] as row (row.title)}
				<div
					class="flex flex-col gap-0.5 py-3 shadow-[inset_0_-1px_0_var(--border)] last:shadow-none"
				>
					<p class="text-heading text-fg">{row.title}</p>
					<p class="text-caption text-fg-muted">{row.text}</p>
				</div>
			{/each}
		</div>
	</div>
{/snippet}

{#snippet signInPreview()}
	<AppearancePreview screen="signin" />
{/snippet}

{#snippet motionPreview()}
	<!-- Even while the saved appearance stops motion, the preview shows what turning it on looks like -->
	<div class={cn('-mb-6', previewMotion && 'allow-motion')}>
		<AuthorizeTiles
			client={{
				id: 'preview',
				name: 'Grafana',
				hasLogo: false,
				hasDarkLogo: false,
				clientType: 'standard'
			}}
			success={previewAuthorized}
			motion={previewMotion}
		/>
	</div>
{/snippet}

{#snippet radiusPreview()}
	<div
		class="bg-surface border-border flex w-full max-w-sm flex-col gap-4 rounded-xl border p-5 shadow-[0_1px_2px_rgb(0_0_0/0.04)]"
	>
		<div class="flex items-center justify-between gap-3">
			<p class="text-heading text-fg">{m.appearance_sample_invite_user()}</p>
			<Badge>{m.admin()}</Badge>
		</div>
		<Input aria-label={m.email()} value="alex@example.com" />
		<div class="text-control text-fg flex items-center gap-3">
			<Switch checked aria-label={m.appearance_sample_send_invite_email()} />
			{m.appearance_sample_send_invite_email()}
		</div>
		<div class="flex justify-end gap-2">
			<Button variant="ghost">{m.cancel()}</Button>
			<Button>{m.appearance_sample_send_invite()}</Button>
		</div>
	</div>
{/snippet}
