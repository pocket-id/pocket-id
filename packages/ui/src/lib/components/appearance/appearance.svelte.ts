import { prefersReducedMotion } from 'svelte/motion';
import { deriveAccent, parseColor, primaryVars } from './color.js';
import { monoTheme } from './mono-theme.js';

export type Mode = 'light' | 'dark';
export type Layout = 'backdrop' | 'sidebar' | 'top-bar' | 'classic';
export type SignInLayout = 'panel' | 'card';
export type SurfaceRole = 'background' | 'sidebar' | 'surface';
type Surfaces = Record<SurfaceRole, string>;
export type Font = { kind: 'serif' } | { kind: 'custom'; name: string };

export type Appearance = {
	layout: Layout;
	// The sign-in pages on desktop: a panel beside the background image, or a card on top of it
	signInLayout: SignInLayout;
	surfaces: Record<Mode, Surfaces>;
	// One color for both modes, which each mode adjusts until its text passes contrast, null keeps the theme's monochrome ink
	primary: string | null;
	// The font of page and dialog titles, Young Serif unless an admin uploads their own, body text always stays DM Sans
	font: Font;
	// The body text size in px, every other text size grows or shrinks with it
	textSize: number;
	// Multiplies every radius token
	radius: number;
	squircle: boolean;
	// Off stops transitions and animations for everyone, as if each visitor's system asked for reduced motion
	animations: boolean;
};

const recessed: Record<Mode, Surfaces> = {
	light: { background: '#f0f0f0', sidebar: '#fafafa', surface: '#ffffff' },
	dark: { background: '#1a1a1a', sidebar: '#161616', surface: '#111111' }
};

// Each layout paints the colors differently, so each starts from colors of its own
// Classic lays its page card in the Surface color on a darker Background, like v2's cards, so in dark mode its card is the lighter of the two
export const layoutSurfaces: Record<Layout, Record<Mode, Surfaces>> = {
	backdrop: recessed,
	sidebar: recessed,
	'top-bar': recessed,
	classic: {
		light: recessed.light,
		dark: { background: '#0f0f0f', sidebar: '#111111', surface: '#1a1a1a' }
	}
};

export const defaultAppearance: Appearance = {
	layout: 'backdrop',
	signInLayout: 'panel',
	surfaces: layoutSurfaces.backdrop,
	primary: null,
	font: { kind: 'serif' },
	textSize: 16,
	radius: 1.25,
	squircle: false,
	animations: true
};

// Older settings stored null for the theme's own color, which the defaults now spell out
// The colors are written into a stylesheet of every page and the backend doesn't check them, so anything but a color must be dropped
const setColors = (colors?: Partial<Record<SurfaceRole, string | null>>) =>
	Object.fromEntries(
		Object.entries(colors ?? {}).filter(
			([, color]) => typeof color === 'string' && parseColor(color)
		)
	);

// Settings saved before a field existed lack it, and older ones may name a layout or a font that is gone
export function parseAppearance(a: Partial<Appearance>): Appearance {
	const layout =
		a.layout && Object.hasOwn(layoutSurfaces, a.layout) ? a.layout : defaultAppearance.layout;
	return {
		...defaultAppearance,
		...a,
		layout,
		signInLayout: a.signInLayout === 'card' ? 'card' : 'panel',
		font: a.font?.kind === 'custom' ? a.font : defaultAppearance.font,
		primary: typeof a.primary === 'string' ? a.primary : defaultAppearance.primary,
		textSize: typeof a.textSize === 'number' ? a.textSize : defaultAppearance.textSize,
		// The radius ends up in the same stylesheet as the colors
		radius: typeof a.radius === 'number' ? a.radius : defaultAppearance.radius,
		surfaces: {
			light: { ...layoutSurfaces[layout].light, ...setColors(a.surfaces?.light) },
			dark: { ...layoutSurfaces[layout].dark, ...setColors(a.surfaces?.dark) }
		}
	};
}

// The theme's body text is 15px, and text gets 1% more letter spacing than the theme
const THEME_TEXT_SIZE = 15;
const TRACKING = 0.01;

const textTokens = [
	'display-l',
	'display-m',
	'display-s',
	'title',
	'heading',
	'body-l',
	'body',
	'control',
	'caption',
	'micro',
	'mono',
	'mono-s',
	'code-cell',
	'xs',
	'sm',
	'xl'
];
const radiusTokens = [
	'radius',
	'radius-xs',
	'radius-sm',
	'radius-md',
	'radius-lg',
	'radius-xl',
	'radius-2xl',
	'radius-3xl',
	'radius-4xl'
];

export type ThemeBase = ReturnType<typeof readThemeBase>;

// Reads the theme's own type, sizes and radii, so it must run while no appearance rule is applied
function readThemeBase() {
	const style = getComputedStyle(document.documentElement);
	const read = (name: string) => style.getPropertyValue(`--${name}`).trim();
	return {
		fontDisplay: read('font-display'),
		radii: radiusTokens.map((r) => ({ token: r, value: read(r) })).filter((r) => r.value),
		text: textTokens.map((t) => ({
			token: t,
			size: read(`text-${t}`),
			leading: read(`text-${t}--line-height`),
			tracking: read(`text-${t}--letter-spacing`)
		}))
	};
}

// Moves every channel of a neutral grey by the same amount
const shade = (hex: string, by: number) =>
	'#' +
	hex
		.slice(1)
		.match(/../g)!
		.map((c) =>
			Math.min(255, Math.max(0, parseInt(c, 16) + by))
				.toString(16)
				.padStart(2, '0')
		)
		.join('');

// Only colors that differ from the theme's own override it, so the default light mode keeps the theme exactly
function surfaceVars(mode: Mode, { background, sidebar, surface }: Surfaces) {
	const theme = monoTheme.tokens[mode];
	const newSidebar = sidebar !== theme.sidebar;
	const newSurface = surface !== theme.surface;
	const vars: Record<string, string> = { 'shell-bg': background };
	if (newSidebar) vars.sidebar = sidebar;

	// Fills and borders become translucent ink, so they read the same on every surface
	if (newSidebar || newSurface) {
		const ink = mode === 'light' ? '0 0 0' : '255 255 255';
		const alpha =
			mode === 'light'
				? { muted: 0.05, hover: 0.067, row: 0.02, selected: 0.08, border: 0.09 }
				: { muted: 0.09, hover: 0.1, row: 0.047, selected: 0.12, border: 0.12 };
		Object.assign(vars, {
			'fill-muted': `rgb(${ink} / ${alpha.muted})`,
			'fill-hover': `rgb(${ink} / ${alpha.hover})`,
			'fill-skeleton': `rgb(${ink} / ${alpha.hover})`,
			'fill-row-hover': `rgb(${ink} / ${alpha.row})`,
			'fill-selected': `rgb(${ink} / ${alpha.selected})`,
			border: `rgb(${ink} / ${alpha.border})`
		});
	}

	// Canvas follows the surface because form separators and calendars paint it to blend into the page
	if (newSurface) {
		Object.assign(vars, {
			surface,
			canvas: surface,
			'surface-raised': mode === 'light' ? '#ffffff' : shade(surface, 18),
			'surface-sunken': shade(surface, mode === 'light' ? -10 : 10)
		});
		if (mode === 'dark') {
			Object.assign(vars, {
				inverse: shade(surface, 31),
				'inverse-hover': shade(surface, 46),
				'inverse-border': shade(surface, 51)
			});
		}
	}
	return vars;
}

// The fit checks contrast against the surface, so it uses the appearance's surface where one is set
function accentFor(a: Appearance, mode: Mode) {
	const surface = a.surfaces[mode].surface;
	const rgb = surface ? parseColor(surface)?.rgb : undefined;
	const inputs = rgb
		? { ...monoTheme.accentInputs[mode], surface: rgb, canvas: rgb }
		: monoTheme.accentInputs[mode];
	return deriveAccent(a.primary ?? 'default', inputs);
}

// The primary as a mode shows it, and the status color it may be mistaken for
export function derivedPrimary(a: Appearance, mode: Mode) {
	const derived = accentFor(a, mode);
	const vars = primaryVars(derived);
	return { fill: vars.primary, fillFg: vars['primary-fg'], nearSemantic: derived.nearSemantic };
}

// A preview neither inherits the saved appearance nor the page's mode, so it sets the theme's whole mode and the draft's colors on top
function previewColorVars(mode: Mode, a: Appearance) {
	return {
		...monoTheme.tokens[mode],
		...primaryVars(accentFor(a, mode)),
		...surfaceVars(mode, a.surfaces[mode])
	};
}

function savedColorVars(mode: Mode, a: Appearance) {
	return {
		...surfaceVars(mode, a.surfaces[mode]),
		...(a.primary ? primaryVars(accentFor(a, mode)) : {})
	};
}

// Falls back to the theme's own title font until the draft has a font
export const draftFontFamily = "'Appearance Draft', 'Young Serif', serif";

// A squircle cuts less off a corner than a circle of the same radius, so this factor makes both curves meet the corner's diagonal at the same point
const SQUIRCLE_RADIUS_SCALE = 1.84;

function typeVars(a: Appearance, base: ThemeBase, full: boolean) {
	const scale = a.textSize / THEME_TEXT_SIZE;
	const vars: Record<string, string> = {};
	for (const t of base.text) {
		if (t.size) vars[`text-${t.token}`] = `calc(${t.size} * ${scale})`;
		if (t.leading) vars[`text-${t.token}--line-height`] = `calc(${t.leading} * ${scale})`;
		if (t.tracking) vars[`text-${t.token}--letter-spacing`] = `calc(${t.tracking} + ${TRACKING}em)`;
	}
	// Browsers without corner-shape draw round corners, which must keep their radius
	const squircle = a.squircle && CSS.supports('corner-shape', 'squircle');
	const radius = a.radius * (squircle ? SQUIRCLE_RADIUS_SCALE : 1);
	if (full || radius !== 1)
		for (const { token, value } of base.radii) vars[token] = `calc(${value} * ${radius})`;
	if (full) vars['appearance-radius'] = String(radius);
	vars['corner-shape'] = squircle ? 'squircle' : 'round';

	// Small tiles are drawn at the default radius, so they scale relative to it
	vars['tile-radius-scale'] = String(radius / defaultAppearance.radius);
	// SVG shapes ignore corner-shape, so they keep the radius of round corners
	vars['svg-radius-scale'] = String(a.radius / defaultAppearance.radius);

	// A custom font replaces the theme's Young Serif, and a preview goes back to it when the draft has none
	if (a.font.kind === 'custom')
		vars['font-display'] = full ? draftFontFamily : "'Appearance Custom', 'Young Serif', serif";
	else if (full) vars['font-display'] = base.fontDisplay;
	return vars;
}

const block = (vars: Record<string, string>) =>
	Object.entries(vars)
		.map(([k, v]) => `--${k}: ${v};`)
		.join(' ');

const fontFace = (family: string, src: string) =>
	`@font-face { font-family: '${family}'; src: url("${src}"); font-display: swap; }`;

// The mode selectors outrank the :root and .dark rules of theme.css
function savedCss(a: Appearance, base: ThemeBase, fontUrl: string) {
	return [
		`html:root { ${block(typeVars(a, base, false))} }`,
		`html:root:not(.dark) { ${block(savedColorVars('light', a))} }`,
		`html.dark:root { ${block(savedColorVars('dark', a))} }`,
		a.font.kind === 'custom' ? fontFace('Appearance Custom', fontUrl) : ''
	].join('\n');
}

// For previews that show another appearance than the page, on elements with the appearance-draft class and the one of their mode
export function draftCss(a: Appearance, base: ThemeBase, fontUrl: string | undefined) {
	return [
		`.appearance-draft { ${block(typeVars(a, base, true))} }`,
		...(['light', 'dark'] as const).map(
			(mode) =>
				`.appearance-draft.${mode} { ${block(previewColorVars(mode, a))} color: var(--fg); color-scheme: ${mode}; }`
		),
		a.font.kind === 'custom' && fontUrl ? fontFace('Appearance Draft', fontUrl) : ''
	].join('\n');
}

let applied: () => Appearance = () => defaultAppearance;

// Themes the page for as long as the calling component lives
// Returns the theme's own values for draftCss, which can't be read anymore once the appearance is applied
export function applyAppearance(appearance: () => Appearance, fontUrl: () => string) {
	applied = appearance;

	// A hot reload mounts the layout again before the old one is gone, so its sheet goes first to read the theme's own values
	document.getElementById('appearance')?.remove();
	const base = readThemeBase();
	const sheet = document.createElement('style');
	sheet.id = 'appearance';
	document.head.append(sheet);

	$effect(() => {
		sheet.textContent = savedCss(appearance(), base, fontUrl());
	});
	$effect(() => {
		document.documentElement.classList.toggle('reduce-motion', !appearance().animations);
	});
	$effect(() => () => {
		sheet.remove();
		document.documentElement.classList.remove('reduce-motion');
	});
	return base;
}

// Script-driven motion checks this, because only CSS sees the reduce-motion class
export const reducedMotion = {
	get current() {
		return prefersReducedMotion.current || !applied().animations;
	}
};
