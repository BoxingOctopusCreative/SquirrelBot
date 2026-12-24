<script lang="ts">
	import GuideContents from '#lib/GuideContents.svelte';
	import HelpLayout from '#lib/HelpLayout.svelte';
	import HelpSection from '#lib/HelpSection.svelte';
	import { guideHref, type Guide, type GuidePage } from '#lib/guide';

	let { guide, page, previous, next }: { guide: Guide; page: GuidePage; previous?: GuidePage; next?: GuidePage } = $props();
</script>

{#key page.slug}
	<HelpLayout title={page.title} intro={page.intro} section={guide.title}>
		{#snippet contents(current)}
			<GuideContents {guide} slug={page.slug} {current} />
		{/snippet}
		{#each page.functions as item (item.id)}
			<HelpSection {item} />
		{/each}
		<nav class="help-pager" aria-label="{guide.title} pages">
			{#if previous}
				<a href={guideHref(guide, previous.slug)} rel="prev">Previous: {previous.title}</a>
			{/if}
			{#if next}
				<a class="next" href={guideHref(guide, next.slug)} rel="next">Next: {next.title}</a>
			{/if}
		</nav>
	</HelpLayout>
{/key}
