<script module lang="ts">
	// How much of the photo shows above the login widget on phones
	const WIDGET_STRIP = 72;

	let backgroundImageExists = $state<boolean | undefined>(undefined);

	// Where the card was when the last auth page left, so the next step grows or slides from there instead of jumping
	let previousCard: { rect: DOMRect; at: number } | undefined;
</script>

<script lang="ts">
	import { beforeNavigate, onNavigate } from '$app/navigation';
	import { getAuthPreview, setLoginWidget } from '#lib/components/auth/auth-util.ts';
	import StaySignedInStep from '#lib/components/auth/stay-signed-in-step.svelte';
	import { ScrollArea } from '@pocket-id/ui/scroll-area';
	import { appearance, reducedMotion } from '#lib/components/appearance/appearance.svelte.ts';
	import { appReveal } from '#lib/stores/app-reveal-store.svelte.ts';
	import { keepSignedIn } from '#lib/stores/keep-signed-in-store.svelte.ts';
	import { cachedBackgroundImage } from '#lib/utils/cached-asset-util.ts';
	import { cn } from '@pocket-id/ui/utils';
	import { cssMs, cssVar } from '#lib/utils/style.ts';
	import { tick, type Snippet } from 'svelte';
	import { fade } from 'svelte/transition';
	import { MediaQuery } from 'svelte/reactivity';

	let {
		children,
		side,
		actions,
		wide = false,
		sheetWidth = '560px',
		done = false
	}: {
		children: Snippet;
		// Follows the children on narrow steps and fills the second column of a wide one, next to the children that stay in view while it scrolls
		side?: Snippet;
		// The step's decision, which follows the side content on narrow steps and otherwise stays below the children while the side content gets a column or the photo
		actions?: Snippet;
		// Steps with scopes or technical details grow the desktop card
		wide?: boolean;
		// How wide the side content may get as a sheet on the photo, which a smaller photo still limits
		sheetWidth?: string;
		// The step has finished, so side content that only keeps a wide card from shrinking is dropped where the card would not resize anyway
		done?: boolean;
	} = $props();

	// Matches the lg breakpoint where a wide card splits into two columns
	const twoColumnQuery = new MediaQuery('(min-width: 1024px)');
	const cardQuery = new MediaQuery('(min-width: 640px)');
	// The preview of the appearance settings shows the draft, and keeps what it learns about the draft's background to itself
	const preview = getAuthPreview();
	const frameViewport = preview?.viewport;
	const isCard = $derived(frameViewport ? frameViewport.width >= 640 : cardQuery.current);
	const isTwoColumn = $derived(
		frameViewport ? frameViewport.width >= 1024 : twoColumnQuery.current
	);
	const look = $derived(preview ? appearance.value : appearance.saved);
	const photoUrl = $derived(
		preview ? appearance.imageUrl('background') : cachedBackgroundImage.getUrl()
	);
	let draftPhotoFailed = $state(false);
	const photo = $derived(
		preview ? !!photoUrl && !draftPhotoFailed : backgroundImageExists !== false
	);
	// The login widget is one narrow card for every step, so it replaces the panel and never splits into columns
	const widget = $derived(look.signInLayout === 'widget');
	setLoginWidget(() => widget);
	// The panel layout puts the content beside the photo on desktop instead of on it, so without a photo the card stays
	const split = $derived(look.signInLayout === 'panel' && isTwoColumn && photo);
	// The second column of a wide step becomes a sheet on the photo, so only a wide step without one widens the content
	const sideOnPhoto = $derived(split && wide && !!side && !keepSignedIn.asking);
	const sheet = $derived(sideOnPhoto && !done);
	const columnsWide = $derived(wide && !sideOnPhoto && !widget);
	// Side content of a finished step only fills a second column, which the login widget lacks
	const sideInCard = $derived(!!side && !sideOnPhoto && !(widget && done));

	let card = $state<HTMLDivElement>();
	let frame = $state<HTMLDivElement>();
	let column = $state<HTMLDivElement>();
	let stack = $state<HTMLDivElement>();
	let surface = $state<HTMLDivElement>();
	// The strip starts at the previous step's height so it follows the sheet instead of zooming out from full height
	let cardHeight = $state((!preview && previousCard?.rect.height) || 0);
	let windowWidth = $state(0);
	let windowHeight = $state(0);
	const innerWidth = $derived(frameViewport?.width ?? windowWidth);
	const innerHeight = $derived(frameViewport?.height ?? windowHeight);
	const fullHeight = $derived(cardHeight >= innerHeight - 1);
	let photoLoaded = $state(!preview && backgroundImageExists === true);

	let last: { rect: DOMRect; width: number; height: number } | undefined;
	let resizing = $state.raw<Animation>();
	let main = $state<HTMLElement>();
	// Where the stack's top sits in the panel once the step has opened centered
	let pinnedTop = $state<number>();
	const pinned = $derived(split ? pinnedTop : undefined);
	let contentBelow = $state(false);

	beforeNavigate(() => {
		if (card && !preview)
			previousCard = { rect: card.getBoundingClientRect(), at: performance.now() };
	});

	// Leaving sign-up for the app unfolds the card into the app's surface, and the settings shell then fades in on it
	// onNavigate runs once the app's data has loaded, so the app swaps in the moment the card covers the screen
	onNavigate((navigation) => {
		if (
			!card ||
			!column ||
			!surface ||
			!navigation.from?.route.id?.startsWith('/signup') ||
			!navigation.to?.route.id?.startsWith('/settings')
		) {
			return;
		}
		appReveal.pending = true;
		return unfold(card, column, surface);
	});

	async function unfold(card: HTMLDivElement, column: HTMLDivElement, surface: HTMLDivElement) {
		await column.animate([{ opacity: 1 }, { opacity: 0 }], {
			duration: cssMs('--dur-fast'),
			easing: cssVar('--ease-in'),
			fill: 'forwards'
		}).finished;

		// A sheet that already fills the phone screen has nothing left to unfold
		const from = card.getBoundingClientRect();
		if (from.width >= innerWidth - 1 && from.height >= innerHeight - 1) return;

		// A separate surface grows over the card, so the card's own resize handling never sees the change
		surface.hidden = false;
		await surface.animate(
			[
				{
					left: `${from.left}px`,
					top: `${from.top}px`,
					width: `${from.width}px`,
					height: `${from.height}px`,
					borderRadius: getComputedStyle(card).borderRadius
				},
				{ left: '0px', top: '0px', width: '100%', height: '100%', borderRadius: '0px' }
			],
			{ duration: cssMs('--dur-unfold'), easing: cssVar('--ease-in-out'), fill: 'forwards' }
		).finished;
	}

	// The stack keeps its final layout while the card animates, so a step that changes mid-animation is still noticed
	$effect(() => {
		if (!card || !column || !stack) return;
		const observer = new ResizeObserver(() => onResize(card!, column!, stack!));
		observer.observe(stack);
		return () => observer.disconnect();
	});

	function onResize(card: HTMLDivElement, column: HTMLDivElement, stack: HTMLDivElement) {
		// An interrupted animation continues from where the card is drawn right now
		// The new layout already applies here, so the sheet is drawn at its previous layout shifted by the running translate
		let drawn: DOMRect | undefined;
		if (resizing && last && !isCard) {
			const dy = parseFloat(getComputedStyle(card).translate.split(' ')[1] ?? '0');
			drawn = new DOMRect(last.rect.x, last.rect.y + dy, last.rect.width, last.rect.height);
		} else if (resizing) {
			drawn = card.getBoundingClientRect();
		}
		settleResize(column);
		fitStrip(card, column, stack);
		cardHeight = card.offsetHeight;
		updateContentBelow();

		// A new page starts from the previous page's card when it left a moment ago
		const entering = !last;
		const from =
			drawn ??
			last?.rect ??
			(!preview && previousCard && performance.now() - previousCard.at < 5000
				? previousCard.rect
				: undefined);
		previousCard = undefined;

		const windowResized = last && (last.width !== innerWidth || last.height !== innerHeight);
		if (pinnedTop === undefined) pin(stack);
		const to = card.getBoundingClientRect();
		last = { rect: to, width: innerWidth, height: innerHeight };
		if (!from || windowResized || reducedMotion.current) return;

		if (isCard) growCard(card, column, from, to, entering || to.width > from.width);
		else if (photo) slideSheet(card, column, from.top - to.top, entering);
		else if (entering) fadeIn(column, 0);
	}

	// The login widget leaves a strip of the photo above its phone card, but a step that would cut into it takes the whole screen instead of leaving a sliver
	// It is written to the element right away, because the card is measured before Svelte would update it
	function fitStrip(card: HTMLDivElement, column: HTMLDivElement, stack: HTMLDivElement) {
		const { paddingTop, paddingBottom } = getComputedStyle(column);
		const height = stack.offsetHeight + parseFloat(paddingTop) + parseFloat(paddingBottom);
		card.style.setProperty(
			'--widget-strip',
			height > innerHeight - WIDGET_STRIP ? '0px' : `${WIDGET_STRIP}px`
		);
	}

	// The content keeps its final size throughout, so the card's edge reveals it instead of it reflowing on every frame
	function growCard(
		card: HTMLDivElement,
		column: HTMLDivElement,
		from: DOMRect,
		to: DOMRect,
		newStep: boolean
	) {
		const sizeChanged =
			Math.abs(to.width - from.width) >= 1 || Math.abs(to.height - from.height) >= 1;
		if (!sizeChanged) {
			if (newStep) fadeIn(column, 0);
			return;
		}

		column.style.width = `${to.width}px`;
		column.style.height = `${to.height}px`;
		column.style.placeSelf = 'center';
		const timing = { duration: cssMs('--dur-slow'), easing: cssVar('--ease-in-out') };
		resizing = card.animate(
			[
				{ width: `${from.width}px`, height: `${from.height}px` },
				{ width: `${to.width}px`, height: `${to.height}px` }
			],
			timing
		);
		// The content panel starts at the window's start edge, so the frame's edge moves with the panel's width
		if (split && frame) {
			frame.animate(
				[{ insetInlineStart: `${from.width}px` }, { insetInlineStart: `${to.width}px` }],
				timing
			);
		}
		resizing.onfinish = () => settleResize(column);

		// A new step fades in once the card is halfway open, while a height change or a retract inside a step only moves the card's edges so the outcome's own animation stays visible
		if (newStep) fadeIn(column, cssMs('--dur-slow') / 2);
	}

	// The sheet's top edge travels from where it was, and a surface extension below it covers the photo while it moves up
	function slideSheet(card: HTMLDivElement, column: HTMLDivElement, dy: number, entering: boolean) {
		if (Math.abs(dy) >= 0.5) {
			resizing = card.animate([{ translate: `0 ${dy}px` }, { translate: '0 0' }], {
				duration: cssMs('--dur-slow'),
				easing: cssVar('--ease-in-out')
			});
			resizing.onfinish = () => settleResize(column);
		}
		if (entering) fadeIn(column, 0);
	}

	// The panel keeps the window's height, so a step pins its top where it opened centered, and content that leaves or arrives within the step never moves the rest
	function pin(stack: HTMLDivElement) {
		if (!split || !main) return;
		pinnedTop = stack.offsetTop - main.offsetTop - parseFloat(getComputedStyle(main).paddingTop);
	}

	// A new window size, or a page that swaps its whole content, centers the step again before pinning it there
	export function repin() {
		pinnedTop = undefined;
		void tick().then(() => stack && pin(stack));
	}

	function fadeIn(column: HTMLDivElement, delay: number) {
		column.animate([{ opacity: 0 }, { opacity: 1 }], {
			duration: cssMs('--dur-base'),
			delay,
			easing: cssVar('--ease-out'),
			fill: 'backwards'
		});
	}

	function settleResize(column: HTMLDivElement) {
		resizing?.cancel();
		resizing = undefined;
		column.style.width = '';
		column.style.height = '';
		column.style.placeSelf = '';
	}

	function updateContentBelow() {
		if (column) contentBelow = column.scrollHeight - column.scrollTop - column.clientHeight > 1;
	}
</script>

<svelte:window
	bind:innerWidth={windowWidth}
	bind:innerHeight={windowHeight}
	onresize={() => {
		// The login widget's phone card follows the window's height, which its content never notices
		if (widget && card && column && stack) {
			fitStrip(card, column, stack);
			cardHeight = card.offsetHeight;
		}
		updateContentBelow();
		repin();
	}}
/>

<!-- The placeholder fill holds the photo's place until it loads -->
<!-- The content panel stays between 550px and 800px wide, and the photo frame takes the rest of the window -->
<!-- The control color only promises enough contrast for controls, so the login widget's links blend it with the text color to stay readable in both modes -->
<div
	class={cn(
		'fixed inset-0 isolate overflow-hidden',
		widget && '[--widget-link:color-mix(in_oklab,var(--primary-control)_70%,var(--fg))]',
		split ? 'bg-surface' : 'sm:bg-sidebar',
		photo && 'max-sm:bg-fill-muted'
	)}
	data-login-widget={widget || undefined}
	style:--panel={split ? (columnsWide ? '800px' : 'clamp(550px, 50%, 800px)') : undefined}
>
	{#if photo}
		<!-- On desktop the photo sits in a frame beside the content panel, with the placeholder fill until it loads -->
		<div
			bind:this={frame}
			class={cn(
				'absolute -z-1',
				split
					? 'bg-fill-muted inset-y-3 start-(--panel) end-3 overflow-hidden rounded-4xl'
					: 'inset-0'
			)}
		>
			<!-- On phones the photo fills the strip above the full-width sheet and follows its top edge, on wider screens it is the backdrop behind the card -->
			<!-- Its height only transitions while the sheet slides, so a page that opens without a slide does not zoom the photo -->
			<img
				src={photoUrl}
				alt=""
				class={cn(
					'pointer-events-none absolute inset-x-0 top-0 h-(--strip) w-full object-cover opacity-0 transition-opacity duration-(--dur-slow) ease-in-out sm:h-full',
					resizing && 'transition-[opacity,height]',
					photoLoaded && 'opacity-100'
				)}
				style:--strip="{fullHeight ? 0 : innerHeight - cardHeight + 12}px"
				onload={() => {
					photoLoaded = true;
					if (!preview) backgroundImageExists = true;
				}}
				onerror={() => {
					if (preview) draftPhotoFailed = true;
					else backgroundImageExists = false;
				}}
			/>

			<!-- The second column of a wide step rises onto the photo, so the content panel keeps its width -->
			{#if sheet}
				<div
					out:fade={{ duration: cssMs('--dur-base') }}
					class="bg-surface shadow-overlay inset-ring-border transition-motion absolute inset-0 m-auto grid h-fit max-h-[calc(100%-64px)] w-[min(var(--sheet-width),100%-64px)] grid-rows-[minmax(0,1fr)] rounded-2xl inset-ring duration-(--dur-slow) ease-(--ease-out) starting:[translate:0_32px] starting:opacity-0"
					style:--sheet-width={sheetWidth}
				>
					<!-- The decision stays in the panel, so the side content's spacing before it has nothing to separate here -->
					<ScrollArea viewportClass="p-10">
						<div class="*:last:mb-0">
							{@render side!()}
						</div>
					</ScrollArea>
				</div>
			{/if}
		</div>
	{/if}

	<div
		bind:this={card}
		class={cn(
			'grid grid-rows-[minmax(0,1fr)]',
			split
				? 'bg-surface absolute inset-y-0 start-0 w-(--panel)'
				: [
						'sm:bg-surface sm:inset-ring-border sm:absolute sm:inset-0 sm:m-auto sm:h-fit sm:max-h-[calc(100%-64px)] sm:w-[min(520px,100%-64px)] sm:overflow-hidden sm:rounded-2xl sm:inset-ring',
						photo && 'sm:shadow-overlay',
						widget && 'sm:w-[min(440px,100%-64px)]',
						wide && !widget && 'lg:w-[min(1040px,100%-64px)]',
						photo
							? 'max-sm:bg-surface max-sm:shadow-overlay max-sm:after:bg-surface max-sm:absolute max-sm:inset-x-0 max-sm:bottom-0 max-sm:max-h-full max-sm:after:absolute max-sm:after:inset-x-0 max-sm:after:top-full max-sm:after:h-dvh'
							: 'max-sm:h-full',
						// The login widget fills the phone down from a strip of the photo, so every step starts at the same height
						photo &&
							(widget
								? 'max-sm:min-h-[calc(100%-var(--widget-strip))]'
								: !fullHeight && 'max-sm:rounded-t-md')
					]
		)}
	>
		<!-- The scroll padding keeps keyboard focus clear of the sticky action panel on phones, sized for its two buttons and a footnote of up to two lines -->
		<!-- Without the photo the side padding itself centres the stack, so the action panel reaches the page edges through it -->
		<div
			bind:this={column}
			class={cn(
				'group/sheet flex min-h-0 flex-col overflow-y-auto max-sm:px-(--sheet-x) max-sm:pb-(--sheet-b) max-sm:has-data-action-panel:scroll-pb-[calc(176px+var(--sheet-b))]',
				widget ? 'sm:px-10 sm:has-data-action-panel:scroll-pb-40' : 'sm:px-12',
				photo
					? '[--sheet-b:calc(24px+env(safe-area-inset-bottom))] [--sheet-x:24px] max-[360px]:[--sheet-x:16px] max-sm:pt-6'
					: '[--sheet-b:24px] [--sheet-x:max(16px,calc((100vw_-_var(--col-auth))/2))]'
			)}
			data-content-below={contentBelow || undefined}
			onscroll={updateContentBelow}
		>
			<!-- Balances the spacer below so the stack stays centered, and keeps a phone page without the photo clear of the top edge -->
			<!-- The login widget's header starts at the card's top edge instead -->
			{#if !widget}
				<div class={cn('shrink-0 sm:h-18', photo ? 'max-sm:hidden' : 'max-sm:h-17')}></div>
			{/if}

			<!-- In two columns the stack shrinks with the card so the side column scrolls on its own instead of the whole card -->
			<main
				bind:this={main}
				style:align-items={pinned === undefined ? undefined : 'flex-start'}
				class={cn(
					'flex flex-[1_0_auto] justify-center',
					widget ? 'items-start sm:pb-10' : 'items-center sm:pt-4 sm:pb-8',
					columnsWide && side && 'lg:min-h-0 lg:shrink'
				)}
			>
				<div
					bind:this={stack}
					style:margin-top={pinned === undefined ? undefined : `${pinned}px`}
					class={cn(
						'flex w-full flex-col',
						photo ? 'sm:max-w-(--col-auth)' : 'max-w-(--col-auth)',
						columnsWide && 'lg:max-w-none',
						columnsWide &&
							side &&
							'lg:before:bg-border lg:relative lg:grid lg:h-full lg:grid-cols-2 lg:grid-rows-[minmax(0,1fr)] lg:gap-x-24 lg:before:absolute lg:before:inset-y-0 lg:before:left-1/2 lg:before:w-px'
					)}
				>
					<!-- Every sign-in page asks in its own card, so the question sits here instead of in each page -->
					{#if keepSignedIn.asking}
						<StaySignedInStep />
					{:else if side && sideInCard}
						<!-- The columns dissolve outside the wide layout, so the phone action panel still sticks to the whole sheet -->
						<div class={cn('contents', columnsWide && 'lg:flex lg:flex-col')}>
							{@render children()}
							{#if columnsWide && isTwoColumn}
								{@render actions?.()}
							{/if}
						</div>
						{#if columnsWide && isTwoColumn}
							<!-- The padding gives focus rings room inside the scroll clip and puts the scrollbar beside the content instead of over it -->
							<ScrollArea class="-m-1 -me-4" viewportClass="p-1 pe-4">
								{@render side()}
							</ScrollArea>
						{:else}
							{@render side()}
							{@render actions?.()}
						{/if}
					{:else}
						{@render children()}
						{@render actions?.()}
					{/if}
				</div>
			</main>

			<!-- Balances the spacer above so the stack stays centered in the desktop card -->
			<!-- On short windows it gives way before the card has to scroll -->
			{#if !widget}
				<div class="max-sm:hidden sm:h-16 sm:min-h-4"></div>
			{/if}
		</div>
	</div>

	<div bind:this={surface} class="bg-surface absolute" hidden></div>
</div>
