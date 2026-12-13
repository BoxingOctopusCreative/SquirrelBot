<script lang="ts">
	import { highlightCode, type CodeLang } from '#lib/codeHighlight';

	let { source, lang }: { source: string; lang: CodeLang } = $props();
	let tokens = $derived(highlightCode(source, lang));
</script>

<pre class="help-code"><code
		>{#each tokens as token, index (index)}<span
				class={{
					'tok-comment': token.kind === 'comment',
					'tok-string': token.kind === 'string',
					'tok-keyword': token.kind === 'keyword',
					'tok-flag': token.kind === 'flag',
					'tok-key': token.kind === 'key',
					'tok-punct': token.kind === 'punct'
				}}>{token.text}</span
			>{/each}</code
	></pre>

<style>
	.tok-comment { color: var(--color-mist); }
	.tok-string { color: var(--color-copper); }
	.tok-keyword,
	.tok-key { color: var(--color-foxfire); }
	.tok-flag { color: #a5b4fc; }
	.tok-punct { color: var(--color-mist); }

	:global(:root[data-theme='light']) .tok-flag { color: #3730a3; }

	@media (prefers-color-scheme: light) {
		:global(:root:not([data-theme='dark'])) .tok-flag { color: #3730a3; }
	}
</style>
