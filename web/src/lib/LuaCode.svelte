<script lang="ts">
	import { highlightLua } from '#lib/luaHighlight';

	let { source }: { source: string } = $props();
	let tokens = $derived(highlightLua(source));
</script>

<span>{#each tokens as token, index (index)}<span
			class={{
				'tok-comment': token.kind === 'comment',
				'tok-string': token.kind === 'string',
				'tok-liquid': token.kind === 'liquid',
				'tok-number': token.kind === 'number',
				'tok-keyword': token.kind === 'keyword',
				'tok-builtin': token.kind === 'builtin',
				'tok-punct': token.kind === 'punct'
			}}>{token.text}</span
		>{/each}</span>

<style>
	.tok-comment { color: var(--color-mist); font-style: italic; }
	.tok-string { color: var(--color-copper); }
	.tok-liquid { color: var(--color-foxfire); }
	.tok-keyword { color: var(--color-berry); }
	.tok-builtin { color: var(--color-foxfire); }
	.tok-punct { color: var(--color-mist); }
	.tok-number { color: #a5b4fc; }
	:global(:root[data-theme='light']) .tok-number { color: #3730a3; }

	@media (prefers-color-scheme: light) {
		:global(:root:not([data-theme='dark'])) .tok-number { color: #3730a3; }
	}
</style>
