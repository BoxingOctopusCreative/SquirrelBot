<script lang="ts">
	import DeveloperContents from '#lib/DeveloperContents.svelte';
	import HelpLayout from '#lib/HelpLayout.svelte';
	import HelpSection from '#lib/HelpSection.svelte';
	import { developerHref, type DeveloperPage } from '#lib/developer';

	let { data }: { data: { guide: DeveloperPage; previous?: DeveloperPage; next?: DeveloperPage } } = $props();
</script>

{#key data.guide.slug}
	<HelpLayout title={data.guide.title} intro={data.guide.intro} section="Developer Guide">
		{#snippet contents(current)}
			<DeveloperContents slug={data.guide.slug} {current} />
		{/snippet}
		{#each data.guide.functions as item (item.id)}
			<HelpSection {item} level={2} />
		{/each}
		<nav class="help-pager" aria-label="Guide pages">
			{#if data.previous}
				<a href={developerHref(data.previous.slug)} rel="prev">Previous: {data.previous.title}</a>
			{/if}
			{#if data.next}
				<a class="next" href={developerHref(data.next.slug)} rel="next">Next: {data.next.title}</a>
			{/if}
		</nav>
	</HelpLayout>
{/key}
