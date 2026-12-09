<script lang="ts">
	import { tick } from 'svelte';
	import EmojiPicker from '#lib/EmojiPicker.svelte';
	import { insertAt, readSelection, type SelectionRange } from '#lib/emoji/insert';
	import LiquidCode from '#lib/LiquidCode.svelte';

	let { value = $bindable(''), maxlength = 4000 }: { value: string; maxlength?: number } = $props();
	let backdrop: HTMLPreElement | undefined;
	let textareaEl = $state<HTMLTextAreaElement | undefined>(undefined);
	let savedRange: SelectionRange = { start: 0, end: 0 };

	function remember(node: HTMLPreElement) {
		backdrop = node;
		return () => {
			backdrop = undefined;
		};
	}

	function follow(node: HTMLTextAreaElement) {
		const sync = () => {
			if (!backdrop) return;
			backdrop.scrollTop = node.scrollTop;
			backdrop.scrollLeft = node.scrollLeft;
		};
		node.addEventListener('scroll', sync);
		node.addEventListener('input', sync);
		return () => {
			node.removeEventListener('scroll', sync);
			node.removeEventListener('input', sync);
		};
	}

	function captureSelection() {
		savedRange = readSelection(textareaEl, value);
	}

	async function insertEmoji(stored: string) {
		const next = insertAt(value, stored, savedRange, maxlength);
		value = next.value;
		await tick();
		if (textareaEl) {
			textareaEl.focus();
			textareaEl.setSelectionRange(next.cursor, next.cursor);
		}
	}

	function restoreFocus() {
		tick().then(() => textareaEl?.focus());
	}
</script>

<div class="liquid-editor">
	<pre {@attach remember} class="liquid-layer" aria-hidden="true"><LiquidCode source={value} /></pre>
	<textarea
		bind:this={textareaEl}
		{@attach follow}
		class="liquid-layer liquid-input"
		bind:value
		{maxlength}
		spellcheck="false"
		autocapitalize="off"
		autocomplete="off"
	></textarea>
	<div class="emoji-corner">
		<EmojiPicker onopen={captureSelection} onselect={insertEmoji} onclose={restoreFocus} />
	</div>
</div>

<style>
	.liquid-editor {
		position: relative;
		box-sizing: border-box;
		min-height: 20rem;
		max-height: 36rem;
		overflow: hidden;
		border: 1px solid var(--color-line);
		border-radius: 0.5rem;
		background: var(--color-night);
		color: var(--color-lichen);
		font-family: var(--font-mono);
		font-size: 0.875rem;
		font-weight: 400;
		line-height: 1.6;
		letter-spacing: 0;
	}

	.liquid-layer {
		box-sizing: border-box;
		position: absolute;
		inset: 0;
		margin: 0;
		padding: 0.75rem 2.85rem 0.75rem 0.85rem;
		border: 0;
		border-radius: 0;
		background: transparent;
		font-family: inherit;
		font-size: inherit;
		font-weight: inherit;
		line-height: inherit;
		letter-spacing: inherit;
		white-space: pre-wrap;
		overflow-wrap: break-word;
		tab-size: 2;
		scrollbar-gutter: stable;
		min-height: 0;
		resize: none;
	}

	pre.liquid-layer {
		overflow: auto;
		scrollbar-width: none;
		pointer-events: none;
	}

	pre.liquid-layer::-webkit-scrollbar {
		display: none;
	}

	.liquid-input {
		z-index: 1;
		overflow: auto;
		color: transparent;
		caret-color: var(--color-lichen);
		-webkit-text-fill-color: transparent;
	}

	.liquid-input::selection {
		background: color-mix(in srgb, var(--color-copper) 35%, transparent);
		color: transparent;
		-webkit-text-fill-color: transparent;
	}

	.emoji-corner {
		position: absolute;
		top: 0.45rem;
		inset-inline-end: 0.45rem;
		z-index: 2;
	}
</style>
