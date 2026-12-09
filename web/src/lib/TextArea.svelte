<script lang="ts">
	import { Textarea } from 'flowbite-svelte';
	import type { ComponentProps } from 'svelte';
	import { tick } from 'svelte';
	import EmojiPicker from '#lib/EmojiPicker.svelte';
	import { insertAt, readSelection, type SelectionRange } from '#lib/emoji/insert';

	type Props = Omit<ComponentProps<typeof Textarea>, 'value'> & {
		value?: string;
	};

	let {
		value = $bindable(''),
		class: className = '',
		disabled = false,
		maxlength,
		...rest
	}: Props = $props();

	let textareaEl = $state<HTMLTextAreaElement | undefined>(undefined);
	let savedRange: SelectionRange = { start: 0, end: 0 };

	function captureSelection() {
		savedRange = readSelection(textareaEl, value);
	}

	async function insertEmoji(stored: string) {
		const next = insertAt(value, stored, savedRange, typeof maxlength === 'number' ? maxlength : undefined);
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

<div class="emoji-textarea relative w-full">
	<Textarea
		bind:value
		bind:elementRef={textareaEl}
		{disabled}
		{maxlength}
		class={className ? `w-full pe-12 ${className}` : 'w-full pe-12'}
		{...rest}
	/>
	{#if !disabled}
		<div class="emoji-corner">
			<EmojiPicker onopen={captureSelection} onselect={insertEmoji} onclose={restoreFocus} />
		</div>
	{/if}
</div>

<style>
	.emoji-corner {
		position: absolute;
		top: 0.35rem;
		inset-inline-end: 0.35rem;
		z-index: 2;
	}
</style>
