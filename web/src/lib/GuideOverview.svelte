<script lang="ts">
	import GuideContents from '#lib/GuideContents.svelte';
	import HelpLayout from '#lib/HelpLayout.svelte';
	import { guideHref, type Guide } from '#lib/guide';

	/** topics lists the sections of each page, for readers looking for one feature. */
	let { guide, topics = false }: { guide: Guide; topics?: boolean } = $props();
</script>

<HelpLayout title={guide.title} intro={guide.intro}>
	{#snippet contents(current)}
		<GuideContents {guide} {current} />
	{/snippet}
	{#each guide.pages as page (page.slug)}
		<section>
			<h2><a href={guideHref(guide, page.slug)}>{page.title}</a></h2>
			<p>{page.intro}</p>
			{#if topics}
				<ul class="help-topics">
					{#each page.functions as item (item.id)}
						<li><a href="{guideHref(guide, page.slug)}#{item.id}">{item.title}</a></li>
					{/each}
				</ul>
			{/if}
		</section>
	{/each}
</HelpLayout>
