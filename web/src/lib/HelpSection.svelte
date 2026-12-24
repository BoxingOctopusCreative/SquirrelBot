<script lang="ts">
	import HelpCode from '#lib/HelpCode.svelte';
	import HelpDiagram from '#lib/HelpDiagram.svelte';
	import HelpText from '#lib/HelpText.svelte';
	import type { HelpFunction } from '#lib/help';

	/** level is the heading level of the section's title. Headings inside it are one lower. */
	let { item, level }: { item: HelpFunction; level: 2 | 3 } = $props();
</script>

<section class="help-function">
	<svelte:element this={`h${level}`} id={item.id} tabindex="-1">{item.title}</svelte:element>
	{#each item.body as piece, index (index)}
		{#if typeof piece === 'string'}
			<p><HelpText text={piece} /></p>
		{:else if 'heading' in piece}
			<svelte:element this={`h${level + 1}`} id={piece.id} tabindex="-1">{piece.heading}</svelte:element>
		{:else if 'code' in piece}
			<HelpCode source={piece.code} lang={piece.lang} />
		{:else if 'items' in piece}
			<ul>
				{#each piece.items as line, lineIndex (lineIndex)}
					<li><HelpText text={line} /></li>
				{/each}
			</ul>
		{:else if 'table' in piece}
			<div class="help-table">
				<table>
					<thead>
						<tr>
							{#each piece.table.head as cell (cell)}<th scope="col">{cell}</th>{/each}
						</tr>
					</thead>
					<tbody>
						{#each piece.table.rows as row (row[0])}
							<tr>
								{#each row as cell, cellIndex (cellIndex)}<td><HelpText text={cell} /></td>{/each}
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{:else if 'diagram' in piece}
			<HelpDiagram diagram={piece.diagram} />
		{:else if 'link' in piece}
			<p>{piece.text} <a href={piece.href}>{piece.link}</a>.</p>
		{:else}
			<figure class="help-shot">
				<img src={piece.src} alt={piece.alt} />
			</figure>
		{/if}
	{/each}
</section>
