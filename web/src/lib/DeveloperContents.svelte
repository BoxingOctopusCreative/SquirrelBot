<script lang="ts">
	import HelpContents from '#lib/HelpContents.svelte';
	import { developerHref, developerPages } from '#lib/developer';

	/** slug is the open page, or empty on the first page of the guide. */
	let { slug = '', current }: { slug?: string; current: string } = $props();
</script>

<ol>
	<li><a href={developerHref()} aria-current={slug === '' ? 'page' : undefined}>Overview</a></li>
	{#each developerPages as page (page.slug)}
		<li>
			<a href={developerHref(page.slug)} aria-current={slug === page.slug ? 'page' : undefined}>{page.title}</a>
			{#if slug === page.slug}
				<HelpContents functions={page.functions} {current} />
			{/if}
		</li>
	{/each}
</ol>
