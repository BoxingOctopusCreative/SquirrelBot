<script lang="ts">
	import { Input } from 'flowbite-svelte';
	import type { ComponentProps } from 'svelte';
	import { tick } from 'svelte';
	import EmojiPicker from '#lib/EmojiPicker.svelte';
	import { insertAt, readSelection, type SelectionRange } from '#lib/emoji/insert';

	type Props = Omit<ComponentProps<typeof Input>, 'value' | 'right'> & {
		value?: string;
	};

	let {
		value = $bindable(''),
		class: className = '',
		disabled = false,
		maxlength,
		...rest
	}: Props = $props();

	let inputEl = $state<HTMLInputElement | undefined>(undefined);
	let savedRange: SelectionRange = { start: 0, end: 0 };

	function captureSelection() {
		savedRange = readSelection(inputEl, value);
	}

	async function insertEmoji(stored: string) {
		const next = insertAt(value, stored, savedRange, typeof maxlength === 'number' ? maxlength : undefined);
		value = next.value;
		await tick();
		if (inputEl) {
			inputEl.focus();
			inputEl.setSelectionRange(next.cursor, next.cursor);
		}
	}

	function restoreFocus() {
		tick().then(() => inputEl?.focus());
	}
</script>

<Input
	bind:value
	bind:elementRef={inputEl}
	{disabled}
	{maxlength}
	class={className ? `pe-12 ${className}` : 'pe-12'}
	{...rest}
>
	{#snippet right()}
		{#if !disabled}
			<EmojiPicker onopen={captureSelection} onselect={insertEmoji} onclose={restoreFocus} />
		{/if}
	{/snippet}
</Input>
