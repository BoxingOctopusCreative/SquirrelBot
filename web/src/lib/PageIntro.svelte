<script lang="ts">
	import { Heading } from 'flowbite-svelte';
	import type { Snippet } from 'svelte';

	let { kicker = '', title, children }: { kicker?: string; title: string; children?: Snippet } = $props();

	const id = $props.id();
	let expanded = $state(false);
	let clipped = $state(false);

	/** Phones show the first lines of a long intro. This finds out if any text is cut off. */
	function watchClipping(node: HTMLElement) {
		const observer = new ResizeObserver(() => {
			if (!expanded) clipped = node.scrollHeight > node.clientHeight + 1;
		});
		observer.observe(node);
		return () => observer.disconnect();
	}
</script>

{#if kicker}
	<p class="mb-1 text-xs font-semibold tracking-widest text-primary-600 uppercase">{kicker}</p>
{/if}
<Heading tag="h1" class="mb-2 font-display text-3xl font-semibold">{title}</Heading>
{#if children}
	<div class="mb-4 max-w-3xl text-gray-600 md:mb-6 dark:text-gray-300">
		<div {id} class={expanded ? '' : 'max-md:line-clamp-3'} {@attach watchClipping}>
			{@render children()}
		</div>
		{#if clipped}
			<button type="button" class="more md:hidden" aria-expanded={expanded} aria-controls={id} onclick={() => (expanded = !expanded)}>
				{expanded ? 'Show Less' : 'Show More'}
			</button>
		{/if}
	</div>
{/if}

<style>
	.more {
		padding: 0;
		border-radius: 0.25rem;
		background: transparent;
		color: var(--color-copper);
		text-decoration: underline;
		text-underline-offset: 0.15em;
	}
</style>
