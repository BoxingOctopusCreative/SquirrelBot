<script lang="ts">
	import Smile from '@lucide/svelte/icons/smile';
	import { tick } from 'svelte';
	import {
		categories,
		customChoice,
		recentChoice,
		searchChoices,
		standardChoice,
		standardsByCategory,
		toneLabels,
		toneSamples,
		type EmojiChoice
	} from '#lib/emoji/catalog';
	import { getGuildEmojis } from '#lib/emoji/context';
	import type { GuildEmoji } from '#lib/types';

	let {
		emojis,
		serverName,
		disabled = false,
		onselect,
		onopen,
		onclose
	}: {
		emojis?: GuildEmoji[];
		serverName?: string;
		disabled?: boolean;
		onselect: (stored: string) => void;
		onopen?: () => void;
		onclose?: () => void;
	} = $props();

	const uid = $props.id();
	const pickerId = `${uid}-picker`;
	const searchId = `${uid}-search`;
	const gridId = `${uid}-grid`;

	const recentKey = 'squirrelbot-emoji-recent';
	const toneKey = 'squirrelbot-emoji-tone';

	const guildContext = getGuildEmojis();
	const resolvedEmojis = $derived(emojis ?? guildContext?.().emojis ?? []);
	const resolvedServerName = $derived(serverName ?? guildContext?.().serverName ?? '');

	let pickerOpen = $state(false);
	let toneOpen = $state(false);
	let pickerQuery = $state('');
	let tone = $state(0);
	let recent = $state<string[]>([]);
	let activeCategory = $state('people');
	let preview = $state<EmojiChoice | null>(null);
	let buttonEl = $state<HTMLButtonElement | undefined>(undefined);
	let pickerEl = $state<HTMLDivElement | undefined>(undefined);
	let pickerBox = $state({ top: 8, left: 8, width: 384, height: 360, grid: 220 });
	let toneLoaded = false;

	const searching = $derived(pickerQuery.trim() !== '');
	const search = $derived(
		searching ? searchChoices(pickerQuery, resolvedEmojis, tone, 96) : { items: [], total: 0 }
	);
	const customChoices = $derived(
		resolvedEmojis.flatMap((emoji) => {
			const choice = customChoice(emoji);
			return choice ? [choice] : [];
		})
	);
	const recentChoices = $derived(
		recent.flatMap((stored) => {
			const choice = recentChoice(stored, resolvedEmojis);
			return choice ? [choice] : [];
		})
	);
	const serverLabel = $derived(resolvedServerName.trim() || 'Server Emoji');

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

	function close() {
		if (!pickerOpen) return;
		pickerOpen = false;
		toneOpen = false;
		onclose?.();
	}

	function choose(stored: string) {
		pickerOpen = false;
		toneOpen = false;
		remember(stored);
		onselect(stored);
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
		if (!buttonEl) return;
		const rect = buttonEl.getBoundingClientRect();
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

	function openPicker() {
		ensureTone();
		recent = readRecent();
		pickerQuery = '';
		preview = null;
		toneOpen = false;
		activeCategory = recent.length > 0 ? 'recent' : resolvedEmojis.length > 0 ? 'server' : 'people';
		onopen?.();
		pickerOpen = true;
		tick().then(() => document.getElementById(searchId)?.focus());
	}

	function togglePicker(event: MouseEvent) {
		event.preventDefault();
		event.stopPropagation();
		if (disabled) return;
		if (pickerOpen) {
			close();
			return;
		}
		placePicker();
		openPicker();
	}

	function portal(node: HTMLElement) {
		document.body.append(node);
		return () => node.remove();
	}

	function trackFrame(_node: HTMLElement) {
		const onChange = () => {
			if (pickerOpen) placePicker();
		};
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
		const grid = document.getElementById(gridId);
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
			close();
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
		if (!pickerOpen) return;
		const target = event.target;
		if (!(target instanceof Node)) {
			close();
			return;
		}
		if (buttonEl?.contains(target) || pickerEl?.contains(target)) return;
		close();
	}

	function onWindowKeydown(event: KeyboardEvent) {
		if (event.key !== 'Escape' || !pickerOpen) return;
		close();
	}
</script>

<svelte:window onclick={onWindowClick} onkeydown={onWindowKeydown} />

<button
	bind:this={buttonEl}
	type="button"
	class="emoji-toggle"
	{disabled}
	aria-label="Emoji Picker"
	aria-expanded={pickerOpen}
	aria-controls={pickerOpen ? pickerId : undefined}
	aria-haspopup="dialog"
	{@attach trackFrame}
	onmousedown={(event) => event.preventDefault()}
	onclick={togglePicker}
>
	<Smile size={18} aria-hidden="true" />
</button>

{#if pickerOpen}
	<div
		bind:this={pickerEl}
		id={pickerId}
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
			id={searchId}
			bind:value={pickerQuery}
			class="search"
			placeholder="Search emojis"
			aria-label="Search emojis"
			autocomplete="off"
			autocapitalize="off"
			spellcheck="false"
			onkeydown={onSearchKeydown}
		/>
		<div id={gridId} class="grid-scroll" onscroll={onGridScroll}>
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
	.emoji-toggle {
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
	.emoji-toggle:hover,
	.emoji-toggle[aria-expanded='true'] {
		background: var(--color-panel);
		color: var(--color-lichen);
	}
	.emoji-toggle:disabled {
		opacity: 0.4;
		cursor: not-allowed;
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
