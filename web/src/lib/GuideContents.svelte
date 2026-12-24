<script lang="ts">
	import HelpContents from '#lib/HelpContents.svelte';
	import { guideHref, type Guide } from '#lib/guide';

	/** slug is the open page, or empty on the first page of the guide. */
	let { guide, slug = '', current }: { guide: Guide; slug?: string; current: string } = $props();
</script>

<ol>
	<li><a href={guideHref(guide)} aria-current={slug === '' ? 'page' : undefined}>Overview</a></li>
	{#each guide.pages as page (page.slug)}
		<li>
			<a href={guideHref(guide, page.slug)} aria-current={slug === page.slug ? 'page' : undefined}>{page.title}</a>
			{#if slug === page.slug}
				<HelpContents functions={page.functions} {current} />
			{/if}
		</li>
	{/each}
</ol>
