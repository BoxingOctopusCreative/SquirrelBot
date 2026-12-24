<script lang="ts">
	import HelpContents from '#lib/HelpContents.svelte';
	import HelpLayout from '#lib/HelpLayout.svelte';
	import HelpSection from '#lib/HelpSection.svelte';
	import { helpIntro, helpSets } from '#lib/help';
</script>

<HelpLayout title="Help" intro={helpIntro}>
	{#snippet contents(current)}
		<ol>
			{#each helpSets as set (set.id)}
				<li>
					<a href="#{set.id}" aria-current={current === set.id ? 'true' : undefined}>{set.title}</a>
					<HelpContents functions={set.functions} {current} />
				</li>
			{/each}
		</ol>
	{/snippet}
	{#each helpSets as set (set.id)}
		<section>
			<h2 id={set.id} tabindex="-1">{set.title}</h2>
			{#each set.functions as item (item.id)}
				<HelpSection {item} level={3} />
			{/each}
		</section>
	{/each}
</HelpLayout>
