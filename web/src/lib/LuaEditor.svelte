<script lang="ts">
	import { tick } from 'svelte';
	import EmojiPicker from '#lib/EmojiPicker.svelte';
	import { insertAt, readSelection, type SelectionRange } from '#lib/emoji/insert';
	import LuaCode from '#lib/LuaCode.svelte';
	import { completeLua, insertion, type Completion, type CompletionResult } from '#lib/luaComplete';

	let {
		value = $bindable(''),
		maxlength = 8000,
		required = false,
		label = 'Script'
	}: { value: string; maxlength?: number; required?: boolean; label?: string } = $props();

	const uid = $props.id();
	const listId = `lua-complete-${uid}`;
	const indentUnit = '  ';

	let backdrop: HTMLPreElement | undefined;
	let textareaEl = $state<HTMLTextAreaElement | undefined>(undefined);
	let marker = $state<HTMLSpanElement | undefined>(undefined);
	let savedRange: SelectionRange = { start: 0, end: 0 };

	let result = $state<CompletionResult | null>(null);
	let active = $state(0);
	let beforeCaret = $state('');
	let popup = $state({ top: 0, left: 0 });
	// After Escape, the next Tab leaves the editor instead of indenting, so keyboard users are never stuck.
	let tabLeaves = false;
	let accepting = false;

	let activeItem = $derived(result ? result.items[active] : undefined);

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
			if (result) place();
		};
		node.addEventListener('scroll', sync);
		node.addEventListener('input', sync);
		return () => {
			node.removeEventListener('scroll', sync);
			node.removeEventListener('input', sync);
		};
	}

	function close() {
		result = null;
		active = 0;
	}

	async function refresh(force: boolean) {
		const el = textareaEl;
		if (!el || el.selectionStart !== el.selectionEnd) return close();
		const caret = el.selectionStart;
		const next = completeLua(el.value, caret, force);
		if (!next) return close();
		const previous = activeItem?.label;
		result = next;
		const kept = previous ? next.items.findIndex((item) => item.label === previous) : -1;
		active = kept >= 0 ? kept : 0;
		beforeCaret = el.value.slice(0, next.from);
		await tick();
		place();
	}

	// place puts the list under the word being completed. The hidden mirror lays out the text
	// before the word exactly as the textarea does, so its end marker is where the word starts.
	function place() {
		if (!marker || !textareaEl) return;
		const lineHeight = parseFloat(getComputedStyle(textareaEl).lineHeight) || 22;
		const width = Math.min(352, textareaEl.clientWidth);
		const left = marker.offsetLeft - textareaEl.scrollLeft;
		popup = {
			top: marker.offsetTop - textareaEl.scrollTop + lineHeight,
			left: Math.max(0, Math.min(left, textareaEl.clientWidth - width))
		};
	}

	function insertText(text: string, from: number, to: number) {
		const el = textareaEl;
		if (!el) return;
		el.focus();
		el.setSelectionRange(from, to);
		// execCommand keeps the browser's undo history; setRangeText is the fallback.
		if (!document.execCommand('insertText', false, text)) {
			el.setRangeText(text, from, to, 'end');
			el.dispatchEvent(new Event('input', { bubbles: true }));
		}
	}

	function accept(item: Completion | undefined) {
		const el = textareaEl;
		if (!item || !result || !el) return;
		const { from, to } = result;
		const { text, caretOffset } = insertion(item, el.value, to);
		accepting = true;
		insertText(text, from, to);
		accepting = false;
		el.setSelectionRange(from + caretOffset, from + caretOffset);
		close();
	}

	function newline() {
		const el = textareaEl;
		if (!el) return;
		const start = el.selectionStart;
		const lineStart = el.value.lastIndexOf('\n', start - 1) + 1;
		const line = el.value.slice(lineStart, start);
		const indent = /^[ \t]*/.exec(line)?.[0] ?? '';
		const code = line.replace(/--.*$/, '').trimEnd();
		const opens = /(\bthen|\bdo|\belse|\brepeat|\bfunction\b[^()]*\([^()]*\)|[{(])$/.test(code);
		insertText('\n' + indent + (opens ? indentUnit : ''), start, el.selectionEnd);
	}

	function onkeydown(event: KeyboardEvent) {
		const leaving = tabLeaves;
		tabLeaves = false;
		if (result) {
			if (event.key === 'ArrowDown') {
				event.preventDefault();
				active = (active + 1) % result.items.length;
				return;
			}
			if (event.key === 'ArrowUp') {
				event.preventDefault();
				active = (active - 1 + result.items.length) % result.items.length;
				return;
			}
			if ((event.key === 'Enter' || event.key === 'Tab') && !event.shiftKey) {
				event.preventDefault();
				accept(activeItem);
				return;
			}
			if (event.key === 'Escape') {
				event.preventDefault();
				event.stopPropagation();
				close();
				return;
			}
		}
		if (event.key === ' ' && (event.ctrlKey || event.metaKey)) {
			event.preventDefault();
			refresh(true);
			return;
		}
		if (event.key === 'Escape') {
			tabLeaves = true;
			return;
		}
		if (event.key === 'Tab' && !event.shiftKey && !event.ctrlKey && !event.altKey && !event.metaKey && !leaving) {
			event.preventDefault();
			const el = event.currentTarget as HTMLTextAreaElement;
			insertText(indentUnit, el.selectionStart, el.selectionEnd);
			return;
		}
		if (event.key === 'Enter' && !event.shiftKey && !event.ctrlKey && !event.altKey && !event.metaKey && !event.isComposing) {
			event.preventDefault();
			newline();
		}
	}

	function oninput(event: Event) {
		if (accepting) return;
		const input = event as InputEvent;
		const typed = input.inputType === 'insertText' && /[A-Za-z0-9_.:]$/.test(input.data ?? '');
		const erased = input.inputType?.startsWith('delete') && result !== null;
		if (typed || erased) refresh(false);
		else close();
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

<div class="lua-wrap">
	<div class="lua-editor">
		<pre {@attach remember} class="lua-layer" aria-hidden="true"><LuaCode source={value} /></pre>
		<pre class="lua-layer lua-mirror" aria-hidden="true">{beforeCaret}<span bind:this={marker}>&#8203;</span></pre>
		<textarea
			bind:this={textareaEl}
			{@attach follow}
			class="lua-layer lua-input"
			bind:value
			{maxlength}
			{required}
			aria-label={label}
			role="combobox"
			aria-autocomplete="list"
			aria-haspopup="listbox"
			aria-expanded={result !== null}
			aria-controls={listId}
			aria-activedescendant={result ? `${listId}-${active}` : undefined}
			spellcheck="false"
			autocapitalize="off"
			autocomplete="off"
			{onkeydown}
			{oninput}
			onblur={close}
			onclick={close}
		></textarea>
		<div class="emoji-corner">
			<EmojiPicker onopen={captureSelection} onselect={insertEmoji} onclose={restoreFocus} />
		</div>
	</div>
	<div class="lua-complete" id={listId} role="listbox" aria-label="Suggestions" hidden={!result} style:top="{popup.top}px" style:left="{popup.left}px">
		{#if result}
			{#each result.items as item, index (item.label)}
				<div
					id="{listId}-{index}"
					role="option"
					tabindex="-1"
					aria-selected={index === active}
					class="lua-option"
					class:active={index === active}
					onmousedown={(event) => {
						event.preventDefault();
						accept(item);
					}}
					onmousemove={() => (active = index)}
				>
					<span class="kind kind-{item.kind}" aria-hidden="true">{item.kind === 'function' ? 'ƒ' : item.kind === 'keyword' ? 'k' : item.kind === 'library' ? '{}' : item.kind === 'field' ? '.' : 'x'}</span>
					<span class="label">{item.label}</span>
					<span class="detail">{item.detail}</span>
				</div>
			{/each}
			{#if activeItem?.doc}<p class="doc">{activeItem.doc}</p>{/if}
		{/if}
	</div>
</div>

<style>
	.lua-wrap {
		position: relative;
	}

	.lua-editor {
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

	.lua-editor:focus-within {
		border-color: var(--color-copper);
		box-shadow: 0 0 0 1px var(--color-copper);
	}

	.lua-layer {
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

	pre.lua-layer {
		overflow: auto;
		scrollbar-width: none;
		pointer-events: none;
	}

	pre.lua-layer::-webkit-scrollbar {
		display: none;
	}

	.lua-mirror {
		visibility: hidden;
	}

	.lua-input {
		z-index: 1;
		overflow: auto;
		color: transparent;
		caret-color: var(--color-lichen);
		-webkit-text-fill-color: transparent;
		outline: none;
	}

	.lua-input::selection {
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

	.lua-complete {
		position: absolute;
		z-index: 30;
		width: min(22rem, 100%);
		max-height: 16rem;
		overflow-y: auto;
		padding: 0.25rem;
		border: 1px solid var(--color-line);
		border-radius: 0.5rem;
		background: var(--color-canopy);
		box-shadow: 0 10px 24px rgb(0 0 0 / 0.3);
		font-family: var(--font-mono);
		font-size: 0.8125rem;
	}

	.lua-complete[hidden] {
		display: none;
	}

	.lua-option {
		display: flex;
		align-items: baseline;
		gap: 0.5rem;
		padding: 0.2rem 0.45rem;
		border-radius: 0.3rem;
		color: var(--color-lichen);
		cursor: pointer;
	}

	.lua-option.active {
		background: var(--color-panel);
	}

	.kind {
		flex: none;
		width: 1.1rem;
		text-align: center;
		color: var(--color-mist);
	}

	.kind-function,
	.kind-variable { color: var(--color-foxfire); }
	.kind-keyword { color: var(--color-berry); }
	.kind-library { color: var(--color-copper); }

	.label {
		flex: none;
	}

	.detail {
		margin-inline-start: auto;
		overflow: hidden;
		color: var(--color-mist);
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.doc {
		margin: 0.25rem 0 0;
		padding: 0.4rem 0.45rem 0.2rem;
		border-top: 1px solid var(--color-line);
		color: var(--color-mist);
		font-family: var(--font-sans, inherit);
		font-size: 0.75rem;
		line-height: 1.4;
		white-space: normal;
	}
</style>
