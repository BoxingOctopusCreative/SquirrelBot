<script lang="ts">
	import { helpHeadings, type HelpFunction } from '#lib/help';

	let { functions, current }: { functions: HelpFunction[]; current: string } = $props();
</script>

<ol>
	{#each functions as item (item.id)}
		<li>
			<a href="#{item.id}" aria-current={current === item.id ? 'true' : undefined}>{item.title}</a>
			{#if helpHeadings(item.body).length > 0}
				<ol>
					{#each helpHeadings(item.body) as heading (heading.id)}
						<li>
							<a href="#{heading.id}" aria-current={current === heading.id ? 'true' : undefined}>{heading.title}</a>
						</li>
					{/each}
				</ol>
			{/if}
		</li>
	{/each}
</ol>
