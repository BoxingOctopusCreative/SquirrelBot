<script lang="ts">
	import { Input } from 'flowbite-svelte';
	import Smile from '@lucide/svelte/icons/smile';
	import { tick } from 'svelte';
	import {
		categories,
		customChoice,
		recentChoice,
		resolveTyped,
		searchChoices,
		shortcodeQuery,
		standardChoice,
		standardsByCategory,
		toneLabels,
		toneSamples,
		type EmojiChoice
	} from '#lib/emoji/catalog';
	import type { GuildEmoji } from '#lib/types';

	let {
		value = $bindable(''),
		emojis = [],
		serverName = '',
		required = false
	}: {
		value?: string;
		emojis?: GuildEmoji[];
		serverName?: string;
		required?: boolean;
	} = $props();

	const recentKey = 'squirrelbot-emoji-recent';
	const toneKey = 'squirrelbot-emoji-tone';

	let pickerOpen = $state(false);
	let toneOpen = $state(false);
	let suggesting = $state(false);
	let pickerQuery = $state('');
	let tone = $state(0);
	let active = $state(0);
	let recent = $state<string[]>([]);
	let activeCategory = $state('people');
	let preview = $state<EmojiChoice | null>(null);
	let inputEl = $state<HTMLInputElement | undefined>(undefined);
	let anchor = $state<HTMLElement | undefined>(undefined);
	let pickerBox = $state({ top: 8, left: 8, width: 384, height: 360, grid: 220 });
	let suggestBox = $state({ top: 0, left: 0, width: 280, maxHeight: 256 });
	let toneLoaded = false;

	const matches = $derived(shortcodeQuery(value) ? searchChoices(shortcodeQuery(value) ?? '', emojis, tone, 8).items : []);
	const suggestions = $derived(suggesting ? matches : []);
	const current = $derived(suggestions.length === 0 ? -1 : Math.min(active, suggestions.length - 1));
	const activeId = $derived.by(() => {
		if (current < 0) return undefined;
		const hit = suggestions[current];
		return hit ? choiceId(hit) : undefined;
	});
	const searching = $derived(pickerQuery.trim() !== '');
	const search = $derived(searching ? searchChoices(pickerQuery, emojis, tone, 96) : { items: [], total: 0 });
	const customChoices = $derived(
		emojis.flatMap((emoji) => {
			const choice = customChoice(emoji);
			return choice ? [choice] : [];
		})
	);
	const recentChoices = $derived(
		recent.flatMap((stored) => {
			const choice = recentChoice(stored, emojis);
			return choice ? [choice] : [];
		})
	);
	const serverLabel = $derived(serverName.trim() || 'Server Emoji');

	function readRecent(): string[] {
		try {
			const parsed = JSON.parse(localStorage.getItem(recentKey) ?? '[]');
			if (!Array.isArray(parsed)) return [];
			return parsed.filter((item) => typeof item === 'string').slice(0, 24);
		} catch {
			return [];
		}
	}

	function readTone(): number {
		try {
			const next = Number(localStorage.getItem(toneKey));
			return next >= 0 && next <= 5 ? next : 0;
		} catch {
			return 0;
		}
	}

	function ensureTone() {
		if (toneLoaded) return;
		toneLoaded = true;
		tone = readTone();
	}

	function remember(stored: string) {
		if (!stored) return;
		try {
			const next = [stored, ...readRecent().filter((item) => item !== stored)].slice(0, 24);
			localStorage.setItem(recentKey, JSON.stringify(next));
			recent = next;
		} catch {
			recent = [stored, ...recent.filter((item) => item !== stored)].slice(0, 24);
		}
	}

	function choose(stored: string) {
		value = stored;
		suggesting = false;
		pickerOpen = false;
		toneOpen = false;
		active = 0;
		remember(stored);
		tick().then(() => inputEl?.focus());
	}

	function onInput(event: Event) {
		ensureTone();
		const field = event.currentTarget;
		if (field instanceof HTMLInputElement) value = field.value;
		pickerOpen = false;
		toneOpen = false;
		const resolved = resolveTyped(value, emojis, tone);
		if (resolved) {
			choose(resolved);
			return;
		}
		active = 0;
		suggesting = shortcodeQuery(value) !== null;
		if (suggesting) placeSuggest();
	}

	function onFocus() {
		ensureTone();
		if (!shortcodeQuery(value)) return;
		placeSuggest();
		suggesting = true;
	}

	async function onKeydown(event: KeyboardEvent) {
		const query = shortcodeQuery(value);
		if (!query) return;
		if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
			if (matches.length === 0) return;
			event.preventDefault();
			const open = suggesting && current >= 0;
			suggesting = true;
			const step = event.key === 'ArrowDown' ? 1 : -1;
			const start = open ? current : step > 0 ? -1 : 0;
			active = (start + step + matches.length) % matches.length;
			await tick();
			const hit = matches[active];
			if (hit) document.getElementById(choiceId(hit))?.scrollIntoView({ block: 'nearest' });
			return;
		}
		if (event.key === 'Escape') {
			event.preventDefault();
			suggesting = false;
			return;
		}
		if (event.key === 'Enter') {
			event.preventDefault();
			const hit = current >= 0 ? suggestions[current] : undefined;
			if (hit) choose(hit.stored);
		}
	}

	function viewport() {
		const view = window.visualViewport;
		const top = view?.offsetTop ?? 0;
		const left = view?.offsetLeft ?? 0;
		const width = view?.width ?? window.innerWidth;
		const height = view?.height ?? window.innerHeight;
		return { top, left, right: left + width, bottom: top + height, width, height };
	}

	function placePicker() {
		if (!anchor) return;
		const rect = anchor.getBoundingClientRect();
		const frame = viewport();
		const margin = 8;
		const width = Math.min(384, frame.width - margin * 2);
		const root = Number.parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
		const gap = 0.1 * root;
		const pad = 0.55 * root;
		const columns = 8;
		const rows = 6;
		const inner = width - pad * 2;
		const cell = (inner - gap * (columns - 1)) / columns;
		const grid = cell * rows + gap * (rows - 1);
		const chrome = pad * 2 + (2.65 * root + 2) + (2.4 * root + 1) + (2.3 * root + 1) + 2;
		const height = Math.min(Math.ceil(chrome + grid), frame.height - margin * 2);
		const gridHeight = Math.max(cell * 3 + gap * 2, height - chrome);
		const left = Math.max(frame.left + margin, Math.min(rect.right - width, frame.right - width - margin));
		const spaceBelow = frame.bottom - rect.bottom - margin;
		const spaceAbove = rect.top - frame.top - margin;
		let top = rect.bottom + 6;
		if (spaceBelow < height && spaceAbove > spaceBelow) top = rect.top - height - 6;
		top = Math.max(frame.top + margin, Math.min(top, frame.bottom - height - margin));
		pickerBox = { top, left, width, height, grid: gridHeight };
	}

	function placeSuggest() {
		if (!inputEl) return;
		const rect = inputEl.getBoundingClientRect();
		const frame = viewport();
		const margin = 8;
		const spaceBelow = frame.bottom - rect.bottom - margin;
		const spaceAbove = rect.top - frame.top - margin;
		const openUp = spaceBelow < 160 && spaceAbove > spaceBelow;
		const maxHeight = Math.max(96, Math.min(256, (openUp ? spaceAbove : spaceBelow) - 6));
		const width = Math.min(rect.width, frame.width - margin * 2);
		const left = Math.max(frame.left + margin, Math.min(rect.left, frame.right - width - margin));
		const top = openUp ? Math.max(frame.top + margin, rect.top - 6 - maxHeight) : rect.bottom + 6;
		suggestBox = { top, left, width, maxHeight };
	}

	function openPicker() {
		ensureTone();
		recent = readRecent();
		pickerQuery = '';
		preview = null;
		toneOpen = false;
		suggesting = false;
		activeCategory = recent.length > 0 ? 'recent' : emojis.length > 0 ? 'server' : 'people';
		pickerOpen = true;
		tick().then(() => document.getElementById('emoji-picker-search')?.focus());
	}

	function togglePicker(event: MouseEvent) {
		if (pickerOpen) {
			pickerOpen = false;
			toneOpen = false;
			return;
		}
		if (event.currentTarget instanceof HTMLElement) anchor = event.currentTarget;
		placePicker();
		openPicker();
	}

	function reposition() {
		if (pickerOpen) placePicker();
		if (suggesting) placeSuggest();
	}

	function portal(node: HTMLElement) {
		document.body.append(node);
		return () => node.remove();
	}

	function trackFrame(_node: HTMLElement) {
		const onChange = () => reposition();
		document.addEventListener('scroll', onChange, true);
		window.addEventListener('resize', onChange);
		window.visualViewport?.addEventListener('resize', onChange);
		window.visualViewport?.addEventListener('scroll', onChange);
		return () => {
			document.removeEventListener('scroll', onChange, true);
			window.removeEventListener('resize', onChange);
			window.visualViewport?.removeEventListener('resize', onChange);
			window.visualViewport?.removeEventListener('scroll', onChange);
		};
	}

	function setTone(next: number) {
		tone = next;
		toneOpen = false;
		try {
			localStorage.setItem(toneKey, String(next));
		} catch {
			// The picker still uses the tone for this visit.
		}
	}

	async function jumpTo(id: string) {
		pickerQuery = '';
		activeCategory = id;
		await tick();
		const grid = document.getElementById('emoji-picker-grid');
		const section = grid?.querySelector(`[data-category="${id}"]`);
		if (section instanceof HTMLElement && grid) grid.scrollTo({ top: section.offsetTop });
	}

	function onGridScroll(event: Event) {
		const grid = event.currentTarget;
		if (!(grid instanceof HTMLElement) || pickerQuery.trim()) return;
		let next = activeCategory;
		for (const section of grid.querySelectorAll<HTMLElement>('[data-category]')) {
			if (section.offsetTop <= grid.scrollTop + 8) next = section.dataset.category ?? next;
		}
		activeCategory = next;
	}

	function onSearchKeydown(event: KeyboardEvent) {
		if (event.key === 'Escape') {
			event.preventDefault();
			pickerOpen = false;
			toneOpen = false;
			inputEl?.focus();
			return;
		}
		if (event.key === 'Enter') {
			event.preventDefault();
			const first = search.items[0];
			if (first) choose(first.stored);
		}
	}

	function keepFocus(event: MouseEvent) {
		const target = event.target;
		if (target instanceof HTMLInputElement) return;
		event.preventDefault();
	}

	function onWindowClick(event: MouseEvent) {
		const target = event.target;
		if (!(target instanceof Element)) {
			pickerOpen = false;
			toneOpen = false;
			suggesting = false;
			return;
		}
		if (target.closest('.emoji-field, #emoji-picker, #emoji-suggestions')) return;
		pickerOpen = false;
		toneOpen = false;
		suggesting = false;
	}

	function onWindowKeydown(event: KeyboardEvent) {
		if (event.key !== 'Escape' || !pickerOpen) return;
		pickerOpen = false;
		toneOpen = false;
		inputEl?.focus();
	}

	function onFocusOut(event: FocusEvent) {
		const next = event.relatedTarget;
		const root = event.currentTarget;
		if (!(root instanceof Element)) return;
		if (!(next instanceof Node) || root.contains(next)) return;
		if (next instanceof Element && next.closest('#emoji-picker, #emoji-suggestions')) return;
		pickerOpen = false;
		toneOpen = false;
		suggesting = false;
	}

	function choiceId(choice: EmojiChoice): string {
		return `emoji-opt-${choice.key.replace(/[^a-zA-Z0-9_-]/g, '-')}`;
	}
</script>

<svelte:window onclick={onWindowClick} onkeydown={onWindowKeydown} />

<div class="emoji-field relative" {@attach trackFrame} onfocusout={onFocusOut}>
	<Input
		bind:value
		bind:elementRef={inputEl}
		{required}
		maxlength={64}
		placeholder=":rofl:"
		autocomplete="off"
		autocapitalize="off"
		spellcheck="false"
		class="pe-12"
		role="combobox"
		aria-label="Emoji"
		aria-autocomplete="list"
		aria-expanded={suggesting}
		aria-controls={suggesting ? 'emoji-suggestions' : undefined}
		aria-activedescendant={activeId}
		oninput={onInput}
		onfocus={onFocus}
		onkeydown={onKeydown}
	>
		{#snippet right()}
			<button
				type="button"
				class="toggle"
				aria-label="Emoji Picker"
				aria-expanded={pickerOpen}
				aria-controls={pickerOpen ? 'emoji-picker' : undefined}
				aria-haspopup="dialog"
				onclick={togglePicker}
			>
				<Smile size={18} aria-hidden="true" />
			</button>
		{/snippet}
	</Input>
	{#if suggesting}
		<ul
			id="emoji-suggestions"
			class="suggest"
			role="listbox"
			{@attach portal}
			style:top="{suggestBox.top}px"
			style:left="{suggestBox.left}px"
			style:width="{suggestBox.width}px"
			style:max-height="{suggestBox.maxHeight}px"
			onmousedown={(event) => event.preventDefault()}
		>
			{#if suggestions.length === 0}
				<li class="empty">No emoji matches.</li>
			{:else}
				{#each suggestions as choice, index (choice.key)}
					<li>
						<button
							id={choiceId(choice)}
							type="button"
							role="option"
							aria-selected={index === current}
							aria-label=":{choice.name}:"
							onmousemove={() => (active = index)}
							onclick={() => choose(choice.stored)}
						>
							{#if choice.image}
								<img src={choice.image} alt="" />
							{:else}
								<span class="glyph">{choice.glyph}</span>
							{/if}
							<span>:{choice.name}:</span>
						</button>
					</li>
				{/each}
			{/if}
		</ul>
	{/if}
	{#if pickerOpen}
		<div
			id="emoji-picker"
			class="picker"
			role="dialog"
			aria-label="Emoji Picker"
			tabindex="-1"
			style:top="{pickerBox.top}px"
			style:left="{pickerBox.left}px"
			style:width="{pickerBox.width}px"
			style:height="{pickerBox.height}px"
			style:--grid-height="{pickerBox.grid}px"
			{@attach portal}
			onmousedown={keepFocus}
		>
			<input
				id="emoji-picker-search"
				bind:value={pickerQuery}
				class="search"
				placeholder="Search emojis"
				aria-label="Search emojis"
				autocomplete="off"
				autocapitalize="off"
				spellcheck="false"
				onkeydown={onSearchKeydown}
			/>
			<div id="emoji-picker-grid" class="grid-scroll" onscroll={onGridScroll}>
				{#if searching}
					<p class="section-label">Search Results</p>
					{#if search.items.length === 0}
						<p class="empty">No emoji matches.</p>
					{:else}
						<div class="emoji-grid">
							{#each search.items as choice (choice.key)}
								{@render emojiButton(choice)}
							{/each}
						</div>
						{#if search.total > search.items.length}
							<p class="empty">Keep typing to narrow this list.</p>
						{/if}
					{/if}
				{:else}
					{#if recentChoices.length > 0}
						<p class="section-label" data-category="recent">Frequently Used</p>
						<div class="emoji-grid">
							{#each recentChoices as choice (choice.key)}
								{@render emojiButton(choice)}
							{/each}
						</div>
					{/if}
					{#if customChoices.length > 0}
						<p class="section-label" data-category="server">{serverLabel}</p>
						<div class="emoji-grid">
							{#each customChoices as choice (choice.key)}
								{@render emojiButton(choice)}
							{/each}
						</div>
					{/if}
					{#each categories as category, index (category.id)}
						{#if standardsByCategory[index].length > 0}
							<p class="section-label" data-category={category.id}>{category.label}</p>
							<div class="emoji-grid">
								{#each standardsByCategory[index] as emoji (emoji.id)}
									{@render emojiButton(standardChoice(emoji, tone))}
								{/each}
							</div>
						{/if}
					{/each}
				{/if}
			</div>
			<div class="preview">
				{#if preview}
					{#if preview.image}
						<img src={preview.image} alt="" />
					{:else}
						<span class="preview-glyph">{preview.glyph}</span>
					{/if}
					<span>:{preview.name}:</span>
				{:else}
					<span>Hover an emoji</span>
				{/if}
			</div>
			<div class="tabs">
				{#if recentChoices.length > 0}
					<button
						type="button"
						class="tab"
						aria-label="Frequently Used"
						aria-pressed={!searching && activeCategory === 'recent'}
						onclick={() => jumpTo('recent')}
					>🕒</button>
				{/if}
				{#if customChoices.length > 0}
					<button
						type="button"
						class="tab"
						aria-label={serverLabel}
						aria-pressed={!searching && activeCategory === 'server'}
						onclick={() => jumpTo('server')}
					>
						{#if customChoices[0].image}
							<img src={customChoices[0].image} alt="" />
						{:else}
							✨
						{/if}
					</button>
				{/if}
				{#each categories as category (category.id)}
					<button
						type="button"
						class="tab"
						aria-label={category.label}
						aria-pressed={!searching && activeCategory === category.id}
						onclick={() => jumpTo(category.id)}
					>{category.icon}</button>
				{/each}
				<div class="tone-wrap">
					<button
						type="button"
						class="tab tone"
						aria-label="Skin Tone"
						aria-expanded={toneOpen}
						onclick={() => (toneOpen = !toneOpen)}
					>{toneSamples[tone] ?? '👍'}</button>
					{#if toneOpen}
						<div class="tones" role="listbox" aria-label="Skin Tone">
							{#each toneSamples as sample, index (sample)}
								<button
									type="button"
									role="option"
									aria-selected={index === tone}
									aria-label={toneLabels[index]}
									onclick={() => setTone(index)}
								>{sample}</button>
							{/each}
						</div>
					{/if}
				</div>
			</div>
		</div>
	{/if}
</div>

{#snippet emojiButton(choice: EmojiChoice)}
	<button
		type="button"
		class="cell"
		aria-label={choice.name}
		onmouseenter={() => (preview = choice)}
		onfocus={() => (preview = choice)}
		onclick={() => choose(choice.stored)}
	>
		{#if choice.image}
			<img src={choice.image} alt="" draggable="false" />
		{:else}
			{choice.glyph}
		{/if}
	</button>
{/snippet}

<style>
	.emoji-field :global(input[aria-label='Emoji']) {
		padding-inline-end: 3rem;
	}
	.emoji-field :global(button.toggle) {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		width: 2.25rem;
		height: 2.25rem;
		min-height: 0;
		padding: 0;
		border: 0;
		border-radius: 0.4rem;
		background: transparent;
		color: var(--color-mist);
		cursor: pointer;
	}
	.emoji-field :global(button.toggle:hover),
	.emoji-field :global(button.toggle[aria-expanded='true']) {
		background: var(--color-panel);
		color: var(--color-lichen);
	}

	.suggest {
		position: fixed;
		z-index: 40;
		margin: 0;
		padding: 0.3rem;
		overflow: auto;
		list-style: none;
		background: var(--color-canopy);
		border: 1px solid var(--color-line);
		border-radius: 0.45rem;
		box-shadow: var(--shadow-popover);
	}
	.suggest button {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		width: 100%;
		min-height: 2.25rem;
		padding: 0.3rem 0.55rem;
		border: 0;
		border-radius: 0.35rem;
		background: transparent;
		color: inherit;
		font-family: var(--font-mono);
		font-weight: 500;
		text-align: left;
		cursor: pointer;
	}
	.suggest button:hover,
	.suggest button[aria-selected='true'] {
		background: var(--color-panel);
	}
	.suggest img,
	.suggest .glyph {
		width: 1.4rem;
		height: 1.4rem;
		font-size: 1.25rem;
		line-height: 1;
		object-fit: contain;
	}

	.picker {
		position: fixed;
		z-index: 40;
		display: flex;
		flex-direction: column;
		max-height: calc(100dvh - 1rem);
		overflow: hidden;
		padding: 0.55rem;
		background: var(--color-canopy);
		border: 1px solid var(--color-line);
		border-radius: 0.7rem;
		box-shadow: var(--shadow-popover);
	}
	.search {
		width: 100%;
		min-height: 2.25rem;
		margin-bottom: 0.4rem;
	}
	.grid-scroll {
		position: relative;
		flex: 1 1 auto;
		height: var(--grid-height);
		max-height: var(--grid-height);
		min-height: 0;
		overflow-x: hidden;
		overflow-y: auto;
		overscroll-behavior: contain;
	}
	.section-label,
	.empty {
		margin: 0;
		padding: 0.35rem 0.2rem;
		color: var(--color-mist);
		font-size: 0.75rem;
		font-weight: 700;
	}
	.section-label {
		position: sticky;
		top: 0;
		z-index: 1;
		background: var(--color-canopy);
	}
	.emoji-grid {
		display: grid;
		grid-template-columns: repeat(8, minmax(0, 1fr));
		gap: 0.1rem;
	}
	.cell {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		aspect-ratio: 1;
		min-height: 0;
		padding: 0;
		border: 0;
		border-radius: 0.4rem;
		background: transparent;
		font-size: 1.4rem;
		line-height: 1;
		cursor: pointer;
	}
	.cell:hover,
	.cell:focus-visible {
		background: var(--color-panel);
	}
	.cell img {
		width: 1.5rem;
		height: 1.5rem;
		object-fit: contain;
	}
	.preview {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		min-height: 2.4rem;
		padding: 0.25rem 0.2rem;
		border-top: 1px solid var(--color-line);
		color: var(--color-mist);
		font-family: var(--font-mono);
		font-size: 0.85rem;
	}
	.preview img,
	.preview-glyph {
		width: 1.6rem;
		height: 1.6rem;
		font-size: 1.5rem;
		line-height: 1;
		object-fit: contain;
	}
	.tabs {
		display: flex;
		align-items: center;
		gap: 0.1rem;
		padding-top: 0.3rem;
		border-top: 1px solid var(--color-line);
		overflow-x: auto;
	}
	.tab,
	.tones button {
		display: inline-flex;
		flex: none;
		align-items: center;
		justify-content: center;
		width: 2rem;
		height: 2rem;
		min-height: 0;
		padding: 0;
		border: 0;
		border-radius: 0.4rem;
		background: transparent;
		font-size: 1.05rem;
		line-height: 1;
		cursor: pointer;
	}
	.tab:hover,
	.tones button:hover,
	.tab[aria-pressed='true'],
	.tones button[aria-selected='true'] {
		background: var(--color-panel);
	}
	.tab[aria-pressed='true'] {
		box-shadow: inset 0 -2px 0 var(--color-copper);
	}
	.tab img {
		width: 1.15rem;
		height: 1.15rem;
		object-fit: contain;
	}
	.tone-wrap {
		position: relative;
		margin-left: auto;
	}
	.tones {
		position: absolute;
		right: 0;
		bottom: 2.3rem;
		display: flex;
		gap: 0.15rem;
		padding: 0.3rem;
		background: var(--color-canopy);
		border: 1px solid var(--color-line);
		border-radius: 0.5rem;
		box-shadow: var(--shadow-float);
	}
</style>
