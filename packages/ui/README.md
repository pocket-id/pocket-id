# @pocket-id/ui

The Svelte components, page layouts, design tokens and fonts of [Pocket ID](https://pocket-id.org), built on [bits-ui](https://bits-ui.com) and Tailwind CSS.

## Installation

```sh
pnpm add @pocket-id/ui bits-ui
```

It needs Svelte 5 and Tailwind CSS 4. Install `svelte-sonner` too if you use the toaster.

The components import [Solar](https://icon-sets.iconify.design/solar/) icons through `unplugin-icons`, so add it with the icon set and register its Vite plugin:

```sh
pnpm add -D unplugin-icons @iconify-json/solar
```

```ts
// vite.config.ts
import Icons from 'unplugin-icons/vite';

export default defineConfig({
	plugins: [sveltekit(), Icons({ compiler: 'svelte' })]
});
```

Import the styles in your Tailwind entry stylesheet:

```css
@import 'tailwindcss';
@import '@pocket-id/ui/styles.css';
```

`styles.css` includes the tokens, fonts and base styles, and registers the components as a Tailwind source.
For the tokens and fonts without the components, import `@pocket-id/ui/theme.css` instead.

## Usage

```svelte
<script lang="ts">
	import { Button } from '@pocket-id/ui/button';
	import * as Dialog from '@pocket-id/ui/dialog';
	import { cn } from '@pocket-id/ui/utils';
</script>

<Button variant="outline">Sign in</Button>
```

Dark mode follows a `dark` class on an ancestor, usually `<html>`.

### Labels

Some components render text of their own, such as the screen reader label of a close button.
It is English by default, and you can translate it once in your root layout:

```ts
import { setUiLabels } from '@pocket-id/ui/labels';

setUiLabels({ close: () => 'Schliessen', optional: () => '(optional)' });
```

Labels you leave out stay English. Add `satisfies UiLabels` to the object to have the type check report the ones that are missing.

### Appearance

`applyAppearance` gives your app the theme an admin picked in Pocket ID, whose `/api/application-configuration` returns it as JSON in `appearance`.
Call it in your root layout:

```ts
import { applyAppearance, parseAppearance } from '@pocket-id/ui/appearance';

// Fills in the defaults for whatever the stored appearance lacks
const appearance = $derived(parseAppearance(stored));

applyAppearance(
	() => appearance,
	() => 'https://id.example.com/api/application-assets/font'
);
```

### Shell

`Shell` frames your pages with the navigation in the layout the appearance names:

```svelte
<script lang="ts">
	import { page } from '$app/state';
	import { activeHref, Shell } from '@pocket-id/ui/shell';
</script>

<Shell
	layout={appearance.layout}
	{groups}
	current={activeHref(groups, page.url.pathname)}
	name="My app"
	{user}
	{onSignOut}
>
	{#snippet logo(className)}
		<img src="/logo.svg" alt="" class={className} />
	{/snippet}
	{@render children()}
</Shell>
```

It needs a `Tooltip.Provider` around it. `SignInFrame` from `@pocket-id/ui/auth` does the same for sign-in pages.

## Fonts

The bundled fonts are DM Sans, Young Serif and JetBrains Mono, licensed under the SIL Open Font License (see `dist/fonts`).
