import type { Attachment } from 'svelte/attachments';

const MIN_FONT_SIZE = 12;

// Shrinks the font size of a single-line, truncating element until its text fits, down to 12px, below which it still truncates
// The text is only an argument so that the template reruns the attachment when it changes
export function fitText(_text: string): Attachment<HTMLElement> {
	return (node) => {
		const fit = () => {
			// Measure the overflow at the font size the stylesheet gives the element
			node.style.fontSize = '';
			if (node.scrollWidth <= node.clientWidth) return;

			// Scale the font size by the overflow
			const fontSize = parseFloat(getComputedStyle(node).fontSize);
			let fitted = Math.max(
				MIN_FONT_SIZE,
				Math.floor((fontSize * node.clientWidth) / node.scrollWidth)
			);
			node.style.fontSize = `${fitted}px`;

			// Glyph widths do not scale exactly with the font size, so step down until the text really fits
			while (node.scrollWidth > node.clientWidth && fitted > MIN_FONT_SIZE) {
				node.style.fontSize = `${--fitted}px`;
			}
		};

		// The element and its link shrink to their content, so only the row they sit in grows when more room opens up
		const observer = new ResizeObserver(fit);
		observer.observe(node.parentElement!.parentElement!);

		// A web font that loads after the first fit changes the width of the text
		document.fonts.addEventListener('loadingdone', fit);
		return () => {
			observer.disconnect();
			document.fonts.removeEventListener('loadingdone', fit);
		};
	};
}
