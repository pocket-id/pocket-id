import { m } from '#lib/paraglide/messages.js';
import AppConfigService from '#lib/services/app-config-service.ts';
import type { AllAppConfig } from '#lib/types/application-configuration.type.ts';
import {
	cachedSquareLogo,
	cachedApplicationLogo,
	cachedBackgroundImage,
	cachedDefaultProfilePicture,
	cachedEmailLogo,
	cachedTitleFont
} from '#lib/utils/cached-asset-util.ts';
import { deepEqual } from '#lib/utils/form-util.ts';
import appConfigStore from '#lib/stores/application-configuration-store.ts';
import { trackUnsavedSection } from '#lib/utils/unsaved-changes-util.svelte.ts';
import {
	applyAppearance,
	defaultAppearance,
	draftCss,
	draftFontFamily,
	layoutSurfaces,
	parseAppearance,
	type Appearance,
	type Font,
	type Layout,
	type Mode,
	type SignInLayout,
	type SurfaceRole
} from '@pocket-id/ui/appearance';
import { mode } from 'mode-watcher';
import { fromStore } from 'svelte/store';

export const layouts: { value: Layout; label: () => string; description: () => string }[] = [
	{
		value: 'backdrop',
		label: m.appearance_layout_backdrop,
		description: m.appearance_layout_backdrop_description
	},
	{
		value: 'sidebar',
		label: m.appearance_layout_sidebar,
		description: m.appearance_layout_sidebar_description
	},
	{
		value: 'top-bar',
		label: m.appearance_layout_top_bar,
		description: m.appearance_layout_top_bar_description
	},
	{
		value: 'classic',
		label: m.appearance_layout_classic,
		description: m.appearance_layout_classic_description
	}
];

export const signInLayouts: {
	value: SignInLayout;
	label: () => string;
	description: () => string;
}[] = [
	{
		value: 'panel',
		label: m.appearance_sign_in_layout_panel,
		description: m.appearance_sign_in_layout_panel_description
	},
	{
		value: 'card',
		label: m.appearance_sign_in_layout_card,
		description: m.appearance_sign_in_layout_card_description
	}
];

export const surfaceRoles: { value: SurfaceRole; label: () => string }[] = [
	{ value: 'background', label: m.appearance_role_background },
	{ value: 'sidebar', label: m.appearance_role_sidebar },
	{ value: 'surface', label: m.appearance_role_surface }
];

export const swatches: Record<Mode, Record<SurfaceRole, string[]>> = {
	light: {
		background: ['#ffffff', '#f5f5f5', '#f0f0f0', '#ebebeb', '#dedede'],
		sidebar: ['#ffffff', '#fafafa', '#f5f5f5', '#f0f0f0', '#e5e5e5'],
		surface: ['#ffffff', '#fcfcfc', '#fafafa', '#f7f7f7', '#f2f2f2']
	},
	dark: {
		background: ['#000000', '#0f0f0f', '#141414', '#1a1a1a', '#262626'],
		sidebar: ['#000000', '#111111', '#161616', '#1a1a1a', '#262626'],
		surface: ['#000000', '#0a0a0a', '#111111', '#1a1a1a', '#242424']
	}
};

// Teal, blue, violet and berry at about the same lightness, each at least 30 degrees of hue away from the error, warning and success colors
export const primaryColors = ['#0f766e', '#2563eb', '#7c3aed', '#b5338a'];

// The custom option has no label because its tile names the uploaded font
export const fonts: { value: Font['kind']; label?: string; family: string }[] = [
	{ value: 'serif', label: 'Young Serif', family: "'Young Serif', serif" },
	// Specimens on the page show the draft, so the custom option names the draft's font
	{ value: 'custom', family: draftFontFamily }
];

export const textSizes: { value: number; label: () => string }[] = [
	{ value: 15, label: m.appearance_text_size_small },
	{ value: 16, label: m.appearance_text_size_default },
	{ value: 17, label: m.appearance_text_size_large }
];

export const radii: { value: number; label: () => string }[] = [
	{ value: 0, label: m.appearance_radius_square },
	{ value: 0.5, label: m.appearance_radius_subtle },
	{ value: 1, label: m.appearance_radius_medium },
	{ value: 1.25, label: m.appearance_radius_round },
	{ value: 1.5, label: m.appearance_radius_rounder }
];

export type BrandImageKey =
	| 'logoLight'
	| 'logoDark'
	| 'background'
	| 'emailLogo'
	| 'favicon'
	| 'squareLogo'
	| 'defaultProfilePicture';

export const brandImages: {
	key: BrandImageKey;
	envVariable: string;
	title: () => string;
	name: () => string;
	description: () => string;
	spec: () => string;
	url: () => string;
	accept: string;
	variant?: 'swatch' | 'background' | 'avatar';
	well?: 'light' | 'dark' | 'surface';
	canReset?: boolean;
	canRemove?: boolean;
	minWidth?: number;
}[] = [
	{
		key: 'logoLight',
		envVariable: 'LOGO_LIGHT_PATH',
		title: m.light_logo,
		name: m.config_image_light_logo,
		description: m.config_light_logo_description,
		spec: m.config_logo_spec,
		url: () => cachedApplicationLogo.getUrl(true),
		accept: 'image/svg+xml, image/png, image/webp, image/jpeg, image/avif, image/gif',
		canReset: true,
		minWidth: 256
	},
	{
		key: 'logoDark',
		envVariable: 'LOGO_DARK_PATH',
		title: m.dark_logo,
		name: m.config_image_dark_logo,
		description: m.config_dark_logo_description,
		spec: m.config_logo_spec,
		url: () => cachedApplicationLogo.getUrl(false),
		accept: 'image/svg+xml, image/png, image/webp, image/jpeg, image/avif, image/gif',
		well: 'dark',
		canReset: true,
		minWidth: 256
	},
	{
		key: 'background',
		envVariable: 'BACKGROUND_IMAGE_PATH',
		title: m.config_signin_background,
		name: m.config_image_background,
		description: m.config_signin_background_description,
		spec: m.config_signin_background_spec,
		url: () => cachedBackgroundImage.getUrl(),
		accept: 'image/jpeg, image/png, image/webp, image/avif, image/gif, image/svg+xml',
		variant: 'background',
		well: 'surface',
		canRemove: true,
		minWidth: 1920
	},
	{
		key: 'emailLogo',
		envVariable: 'EMAIL_LOGO_PATH',
		title: m.email_logo,
		name: m.config_image_email_logo,
		description: m.config_email_logo_description,
		spec: m.config_email_logo_spec,
		url: () => cachedEmailLogo.getUrl(),
		accept: 'image/png, image/jpeg'
	},
	{
		key: 'favicon',
		envVariable: 'FAVICON_PATH',
		title: m.favicon,
		name: m.config_image_favicon,
		description: m.config_favicon_description,
		spec: m.config_favicon_spec,
		url: () => '/api/application-assets/favicon',
		accept: 'image/svg+xml, image/png, image/x-icon'
	},
	{
		key: 'squareLogo',
		envVariable: 'SQUARE_LOGO_PATH',
		title: m.square_logo,
		name: m.config_image_square_logo,
		description: m.config_square_logo_description,
		spec: m.config_square_logo_spec,
		url: () => cachedSquareLogo.getUrl(),
		accept: 'image/png',
		minWidth: 512
	},
	{
		key: 'defaultProfilePicture',
		envVariable: 'DEFAULT_PROFILE_PICTURE_PATH',
		title: m.default_profile_picture,
		name: m.config_image_default_profile_picture,
		description: m.config_default_profile_picture_description,
		spec: m.config_default_profile_picture_spec,
		url: () => cachedDefaultProfilePicture.getUrl(),
		accept: 'image/png, image/jpeg, image/webp',
		variant: 'avatar',
		canRemove: true
	}
];

const appConfigService = new AppConfigService();
const config = fromStore(appConfigStore);

const objectUrls = new WeakMap<File, string>();
const objectUrl = (file: File) => {
	let url = objectUrls.get(file);
	if (!url) objectUrls.set(file, (url = URL.createObjectURL(file)));
	return url;
};

// The app shows the saved appearance, the draft only shows inside .appearance-draft previews until the unsaved-changes bar saves it
class AppearanceDraft {
	value = $state<Appearance>(parseAppearance({}));
	// A file to upload, null to reset or remove the image, missing while unchanged
	images = $state<Partial<Record<BrandImageKey, File | null>>>({});
	// Bumped on discard so image fields that keep their own preview can remount
	imagesKey = $state(0);
	// The last font uploaded into the draft, which stays on offer while another font is picked
	fontFile = $state<File>();
	// The names of the asset files set in the environment, keyed by their variable, which can't be changed here
	envFiles = $state<Record<string, string>>({});
	// Set while UI_CONFIG_DISABLED or APPEARANCE holds the appearance, so its options can be tried in the previews but never saved
	locked = $state(false);

	saved = $derived(parseAppearance(config.current?.appearance ?? {}));

	changes = $derived(
		(this.locked
			? 0
			: (Object.keys(defaultAppearance) as (keyof Appearance)[]).filter(
					(key) => !deepEqual(this.value[key], this.saved[key])
				).length + (this.value.font.kind === 'custom' && this.fontFile ? 1 : 0)) +
			Object.keys(this.images).length
	);

	// The custom font to offer: the one uploaded into the draft, the one FONT_PATH sets, or else the saved one
	customFont = $derived.by(() => {
		if (this.fontFile) return { name: fontName(this.fontFile.name), url: objectUrl(this.fontFile) };
		if (this.envFiles.FONT_PATH)
			return { name: fontName(this.envFiles.FONT_PATH), url: cachedTitleFont.getUrl() };
		if (this.saved.font.kind === 'custom')
			return { name: this.saved.font.name, url: cachedTitleFont.getUrl() };
		return null;
	});

	// The URL to show for an image: the pending file, the saved image, or null once it is removed
	imageUrl(key: BrandImageKey) {
		const file = this.images[key];
		if (file === null) return null;
		if (!file) return brandImages.find((image) => image.key === key)!.url();
		return objectUrl(file);
	}

	setImage(key: BrandImageKey, file: File | null | undefined) {
		if (file === undefined) delete this.images[key];
		else this.images[key] = file;
	}

	// Colors still at the old layout's defaults move to the new layout's, while colors an admin picked stay
	setLayout(layout: Layout) {
		const from = layoutSurfaces[this.value.layout];
		const to = layoutSurfaces[layout];
		for (const mode of ['light', 'dark'] as const) {
			for (const role of Object.keys(to[mode]) as SurfaceRole[]) {
				if (this.value.surfaces[mode][role] === from[mode][role])
					this.value.surfaces[mode][role] = to[mode][role];
			}
		}
		this.value.layout = layout;
	}

	setFont(kind: Font['kind']) {
		this.value.font =
			kind === 'custom' && this.customFont
				? { kind: 'custom', name: this.customFont.name }
				: { kind: 'serif' };
	}

	uploadFont(file: File) {
		this.fontFile = file;
		this.setFont('custom');
	}

	// The files go first, so no one gets an appearance whose font or images are still missing
	async save(update: (config: Partial<AllAppConfig>) => Promise<void>) {
		const {
			logoLight,
			logoDark,
			background,
			emailLogo,
			favicon,
			squareLogo,
			defaultProfilePicture
		} = this.images;
		const font = this.locked
			? undefined
			: this.value.font.kind === 'custom'
				? this.fontFile
				: this.saved.font.kind === 'custom'
					? null
					: undefined;
		await Promise.all([
			font === null ? appConfigService.deleteFont() : font && appConfigService.updateFont(font),
			favicon && appConfigService.updateFavicon(favicon),
			squareLogo && appConfigService.updateSquareLogo(squareLogo),
			emailLogo && appConfigService.updateEmailLogo(emailLogo),
			logoLight === null
				? appConfigService.deleteLogo(true)
				: logoLight && appConfigService.updateLogo(logoLight, true),
			logoDark === null
				? appConfigService.deleteLogo(false)
				: logoDark && appConfigService.updateLogo(logoDark, false),
			defaultProfilePicture === null
				? appConfigService.deleteDefaultProfilePicture()
				: defaultProfilePicture &&
					appConfigService.updateDefaultProfilePicture(defaultProfilePicture),
			background === null
				? appConfigService.deleteBackgroundImage()
				: background && appConfigService.updateBackgroundImage(background)
		]);
		// A locked appearance keeps its draft, including the uploaded font, so the previews still show what was tried
		if (!this.locked) {
			await update({ appearance: $state.snapshot(this.value) });
			this.fontFile = undefined;
		}
		this.images = {};
	}

	discard() {
		this.value = structuredClone(this.saved);
		this.images = {};
		this.fontFile = undefined;
		this.imagesKey++;
	}
}

export const appearance = new AppearanceDraft();

// The previews switch between light and dark on their own, so the app keeps its mode while an admin compares both
class PreviewMode {
	#picked = $state<Mode | null>(null);

	// It follows the app's mode until a preview's switch picks one
	get current(): Mode {
		return this.#picked ?? (mode.current === 'dark' ? 'dark' : 'light');
	}

	set current(value: Mode) {
		this.#picked = value;
	}
}

export const previewMode = new PreviewMode();

// The classes of an element that shows the draft in the preview mode, every such element needs both
export const previewClass = () => `appearance-draft ${previewMode.current}`;

// Registers the draft with the unsaved-changes bar for as long as the calling component lives
// Leaving the form takes saving or discarding the draft, so the form starts it from the saved appearance, which only arrives with the app config
export function trackAppearance(
	update: (config: Partial<AllAppConfig>) => Promise<void>,
	envFiles: Record<string, string>,
	locked: boolean
) {
	appearance.envFiles = envFiles;
	appearance.locked = locked;
	appearance.discard();
	trackUnsavedSection(
		() => appearance.changes,
		() => appearance.save(update),
		() => appearance.discard()
	);
}

// Font files are usually named Family-Style, like BricolageGrotesque-VariableFont_wght.ttf, so the name is the part before the first hyphen with its words split apart
const fontName = (fileName: string) =>
	fileName
		.replace(/\.[^.]+$/, '')
		.split('-')[0]
		.replace(/([a-z])([A-Z])/g, '$1 $2')
		.replaceAll('_', ' ')
		.trim() || fileName;

// Writes the saved appearance for the app and the draft for the previews for as long as the calling component lives
export function applySavedAndDraft() {
	const base = applyAppearance(
		() => appearance.saved,
		() => cachedTitleFont.getUrl()
	);
	const sheet = document.createElement('style');
	document.head.append(sheet);

	$effect(() => {
		sheet.textContent = draftCss(appearance.value, base, appearance.customFont?.url);
	});
	$effect(() => () => sheet.remove());
}
