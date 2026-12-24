<script lang="ts">
	import { onMount, type Snippet } from 'svelte';
	import Legal from '#lib/Legal.svelte';

	let {
		title,
		intro,
		section,
		contents,
		children
	}: {
		title: string;
		intro: string;
		/** The guide this page is part of, when it is one of several pages. */
		section?: string;
		/** The table of contents. It gets the id of the heading being read. */
		contents: Snippet<[string]>;
		children: Snippet;
	} = $props();

	let current = $state('');
	let sections: HTMLElement;

	function headings(): HTMLElement[] {
		return [...document.querySelectorAll<HTMLElement>('.help-sections :is(h2, h3, h4)[id]')];
	}

	function mark() {
		const all = headings();
		current = (all.findLast((heading) => heading.getBoundingClientRect().top <= 32) ?? all[0])?.id ?? '';
	}

	onMount(() => {
		const id = window.location.hash.replace(/^#/, '');
		const heading = headings().find((item) => item.id === id);
		if (heading) {
			heading.focus();
			return hold(heading);
		}
		mark();
	});

	/**
	 * Keeps a linked heading at the top of the window while fonts and images above it load
	 * and push it down. It lets go as soon as the reader does anything.
	 */
	function hold(heading: HTMLElement): () => void {
		const inputs = ['wheel', 'touchstart', 'pointerdown', 'keydown'];
		const observer = new ResizeObserver(() => {
			heading.scrollIntoView();
			mark();
		});
		function release() {
			observer.disconnect();
			for (const input of inputs) window.removeEventListener(input, release);
		}
		heading.scrollIntoView();
		observer.observe(sections);
		for (const input of inputs) window.addEventListener(input, release, { passive: true });
		return release;
	}
</script>

<svelte:window onscroll={mark} />

<Legal {title} {intro} {section}>
	<div class="help-layout">
		<div class="help-toc-col">
			<nav class="help-toc" aria-label="Table of contents">
				{@render contents(current)}
			</nav>
		</div>
		<div class="help-sections" bind:this={sections}>
			{@render children()}
		</div>
	</div>
</Legal>
