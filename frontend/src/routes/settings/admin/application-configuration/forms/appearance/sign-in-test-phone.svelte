<script lang="ts">
	import { m } from '#lib/paraglide/messages.js';
	import { getAllContexts, mount, unmount } from 'svelte';
	import type { Attachment } from 'svelte/attachments';
	import SignInTestScreens, { type Screen } from './sign-in-test-screens.svelte';

	let {
		screen = $bindable(),
		stageClass,
		onescape
	}: {
		screen: Screen;
		// The classes that put the draft on the element around the steps, which the frame's document can't inherit
		stageClass: string;
		onescape: () => void;
	} = $props();

	// The size of a common phone, drawn smaller where the window is too low for it
	const viewport = { width: 390, height: 844 };
	const BEZEL = 10;
	const MARGIN = 24;
	const outer = { width: viewport.width + 2 * BEZEL, height: viewport.height + 2 * BEZEL };

	let stageHeight = $state(0);
	const scale = $derived(Math.min(1, Math.max(0, stageHeight - 2 * MARGIN) / outer.height));

	const contexts = getAllContexts();
	let stage = $state.raw<HTMLElement>();

	$effect(() => {
		if (stage) stage.className = stageClass;
	});

	// Media queries only follow the size of a document, so the steps are rendered into a frame of their own to get the real phone layout
	// They stay part of this app, so they share the draft and the current step without another page being loaded
	const renderSteps: Attachment<HTMLIFrameElement> = (frame) => {
		let steps: Record<string, unknown> | undefined;
		let removed = false;

		async function render() {
			const doc = frame.contentDocument;
			if (!doc || steps) return;

			doc.documentElement.className = document.documentElement.className;
			doc.documentElement.lang = document.documentElement.lang;
			doc.documentElement.dir = document.documentElement.dir;

			// The steps only appear once every style is there, so they never flash unstyled
			const styles = [...document.querySelectorAll('link[rel="stylesheet"], style')].map(
				(style) => doc.importNode(style, true) as HTMLElement
			);
			const loaded = styles
				.filter((style) => style.localName === 'link')
				.map(
					(link) =>
						new Promise((resolve) => {
							link.onload = link.onerror = resolve;
						})
				);
			doc.head.append(...styles);
			await Promise.all(loaded);
			if (removed) return;

			// Key presses inside the frame never reach the dialog around it
			doc.addEventListener('keydown', (e) => e.key === 'Escape' && onescape());

			stage = doc.body.appendChild(doc.createElement('div'));
			steps = mount(SignInTestScreens, {
				target: stage,
				context: contexts,
				props: {
					viewport,
					get screen() {
						return screen;
					},
					set screen(value) {
						screen = value;
					}
				}
			});
		}

		frame.addEventListener('load', render);
		return () => {
			removed = true;
			frame.removeEventListener('load', render);
			if (steps) void unmount(steps);
		};
	};
</script>

<div
	bind:clientHeight={stageHeight}
	class="bg-surface-sunken grid min-h-0 flex-1 place-items-center overflow-hidden"
>
	<div style:width="{outer.width * scale}px" style:height="{outer.height * scale}px">
		<div
			class="shadow-overlay origin-top-left overflow-hidden rounded-[52px] border-black bg-black rtl:origin-top-right"
			style:width="{outer.width}px"
			style:height="{outer.height}px"
			style:border-width="{BEZEL}px"
			style:scale
		>
			<iframe
				title={m.appearance_test_sign_in()}
				srcdoc="<!doctype html>"
				class="block size-full rounded-[42px]"
				{@attach renderSteps}
			></iframe>
		</div>
	</div>
</div>
