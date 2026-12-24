<script lang="ts">
	import DeveloperContents from '#lib/DeveloperContents.svelte';
	import HelpLayout from '#lib/HelpLayout.svelte';
	import { developerHref, developerIntro, developerPages } from '#lib/developer';
</script>

<HelpLayout title="Developer Guide" intro={developerIntro}>
	{#snippet contents(current)}
		<DeveloperContents {current} />
	{/snippet}
	{#each developerPages as page (page.slug)}
		<section>
			<h2><a href={developerHref(page.slug)}>{page.title}</a></h2>
			<p>{page.intro}</p>
		</section>
	{/each}
</HelpLayout>
