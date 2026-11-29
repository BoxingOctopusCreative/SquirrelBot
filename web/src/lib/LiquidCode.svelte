<script lang="ts">
	import { highlightLiquid } from '#lib/liquidHighlight';

	let { source }: { source: string } = $props();
	let tokens = $derived(highlightLiquid(source));
</script>

<span>{#each tokens as token, index (index)}<span class={{ 'tok-md': token.kind === 'md', 'tok-string': token.kind === 'string', 'tok-variable': token.kind === 'variable', 'tok-filter': token.kind === 'filter', 'tok-punct': token.kind === 'punct' }}>{token.text}</span>{/each}</span>

<style>
	.tok-md { color: var(--color-berry); }
	.tok-string { color: var(--color-copper); }
	.tok-variable { color: var(--color-foxfire); }
	.tok-punct { color: var(--color-mist); }
	.tok-filter { color: #a5b4fc; }
	:global(:root[data-theme='light']) .tok-filter { color: #3730a3; }

	@media (prefers-color-scheme: light) {
		:global(:root:not([data-theme='dark'])) .tok-filter { color: #3730a3; }
	}
</style>
