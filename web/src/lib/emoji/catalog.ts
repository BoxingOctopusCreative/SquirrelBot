// Discord shortcodes: the primary name, then aliases. Tones are the five Fitzpatrick variants.
import raw from './standard.json' with { type: 'json' };
import type { GuildEmoji } from '#lib/types';

export type StandardEmoji = {
	id: string;
	native: string;
	category: number;
	tones: string[];
};

export type EmojiChoice = {
	key: string;
	name: string;
	stored: string;
	glyph: string;
	image: string;
};

export type EmojiSearch = {
	items: EmojiChoice[];
	total: number;
};

type Row = {
	id: string;
	native: string;
	category: number;
	aliases?: string[];
	tones?: string[];
};

type IndexedEmoji = StandardEmoji & { keys: string[] };

export const categories = [
	{ id: 'people', label: 'Smileys & People', icon: '😀' },
	{ id: 'nature', label: 'Animals & Nature', icon: '🐻' },
	{ id: 'food', label: 'Food & Drink', icon: '🍔' },
	{ id: 'activity', label: 'Activities', icon: '⚽' },
	{ id: 'travel', label: 'Travel & Places', icon: '✈️' },
	{ id: 'objects', label: 'Objects', icon: '💡' },
	{ id: 'symbols', label: 'Symbols', icon: '🔣' },
	{ id: 'flags', label: 'Flags', icon: '🚩' }
] as const;

export const toneLabels = ['Default', 'Light', 'Medium-Light', 'Medium', 'Medium-Dark', 'Dark'] as const;

const standards: IndexedEmoji[] = (raw as Row[]).map((row) => {
	const names = [row.id, ...(row.aliases ?? [])];
	return {
		id: row.id,
		native: row.native,
		category: row.category,
		tones: row.tones ?? [],
		keys: names.map((name) => normalizeQuery(name))
	};
});

const byName = new Map<string, IndexedEmoji>();
for (const emoji of standards) {
	for (const key of emoji.keys) {
		if (!byName.has(key)) byName.set(key, emoji);
	}
}

const byGlyph = new Map<string, IndexedEmoji>();
for (const emoji of standards) {
	if (!byGlyph.has(emoji.native)) byGlyph.set(emoji.native, emoji);
	for (const tone of emoji.tones) {
		if (!byGlyph.has(tone)) byGlyph.set(tone, emoji);
	}
}

const thumbsup = byName.get('thumbsup');
export const toneSamples: readonly string[] = thumbsup
	? [thumbsup.native, ...thumbsup.tones]
	: ['👍', '👍🏻', '👍🏼', '👍🏽', '👍🏾', '👍🏿'];

export const standardsByCategory: StandardEmoji[][] = categories.map(() => []);
for (const emoji of standards) {
	standardsByCategory[emoji.category]?.push(emoji);
}

export function normalizeQuery(rawQuery: string): string {
	let compact = rawQuery.trim().toLowerCase().replace(/\s+/g, '_').replaceAll(':', '');
	compact = compact.normalize('NFD').replace(/\p{M}/gu, '');
	if (compact === '+1' || compact === '-1') return compact;
	return compact.replaceAll('-', '_').replace(/^_+|_+$/g, '');
}

export function shortcodeQuery(value: string): string | null {
	const match = /^:([\p{L}0-9_+-]+):?$/u.exec(value.trim());
	if (!match) return null;
	const query = normalizeQuery(match[1]);
	return query || null;
}

export function glyphFor(emoji: StandardEmoji, tone: number): string {
	if (tone <= 0) return emoji.native;
	return emoji.tones[tone - 1] ?? emoji.native;
}

export function standardChoice(emoji: StandardEmoji, tone: number): EmojiChoice {
	const glyph = glyphFor(emoji, tone);
	return { key: `std:${emoji.id}`, name: emoji.id, stored: glyph, glyph, image: '' };
}

export function customImage(emoji: GuildEmoji): string {
	if (!/^\d{17,20}$/.test(emoji.id)) return '';
	const ext = emoji.animated ? 'gif' : 'png';
	return `https://cdn.discordapp.com/emojis/${emoji.id}.${ext}?size=48`;
}

export function storedEmojiFace(stored: string, custom: GuildEmoji[]): { label: string; image: string } {
	const match = /^([^:\s]+):(\d{17,20})$/.exec(stored);
	if (!match) return { label: stored, image: '' };
	const guild = custom.find((emoji) => emoji.id === match[2]);
	const name = guild?.name ?? match[1];
	const image = guild ? customImage(guild) : `https://cdn.discordapp.com/emojis/${match[2]}.png?size=48`;
	return { label: `:${name}:`, image };
}

export function customChoice(emoji: GuildEmoji): EmojiChoice | null {
	if (!/^[\p{L}0-9_+-]{1,32}$/u.test(emoji.name) || !/^\d{17,20}$/.test(emoji.id)) return null;
	const image = customImage(emoji);
	if (!image) return null;
	return {
		key: `custom:${emoji.id}`,
		name: emoji.name,
		stored: `${emoji.name}:${emoji.id}`,
		glyph: '',
		image
	};
}

export function recentChoice(stored: string, custom: GuildEmoji[]): EmojiChoice | null {
	const guild = custom.find((emoji) => `${emoji.name}:${emoji.id}` === stored);
	if (guild) return customChoice(guild);
	if (stored.includes(':')) return null;
	const match = byGlyph.get(stored);
	return {
		key: `recent:${stored}`,
		name: match?.id ?? 'emoji',
		stored,
		glyph: stored,
		image: ''
	};
}

export function searchChoices(query: string, custom: GuildEmoji[], tone: number, limit: number): EmojiSearch {
	const needle = normalizeQuery(query);
	if (!needle) return { items: [], total: 0 };
	const ranked: { choice: EmojiChoice; rank: number; name: string }[] = [];
	for (const emoji of custom) {
		const choice = customChoice(emoji);
		if (!choice) continue;
		const score = scoreName(normalizeQuery(emoji.name), needle);
		if (score === null) continue;
		ranked.push({ choice, rank: score * 2, name: choice.name });
	}
	for (const emoji of standards) {
		let best: number | null = null;
		for (const key of emoji.keys) {
			const score = scoreName(key, needle);
			if (score === null) continue;
			best = best === null ? score : Math.min(best, score);
		}
		if (best === null) continue;
		ranked.push({ choice: standardChoice(emoji, tone), rank: best * 2 + 1, name: emoji.id });
	}
	ranked.sort((a, b) => a.rank - b.rank || a.name.localeCompare(b.name));
	return { items: ranked.slice(0, limit).map((item) => item.choice), total: ranked.length };
}

export function resolveTyped(value: string, custom: GuildEmoji[], tone: number): string | null {
	const match = /^:([\p{L}0-9_+-]+):$/u.exec(value.trim());
	if (!match) return null;
	const needle = normalizeQuery(match[1]);
	if (!needle) return null;
	const hits: EmojiChoice[] = [];
	for (const emoji of custom) {
		if (normalizeQuery(emoji.name) !== needle) continue;
		const choice = customChoice(emoji);
		if (choice) hits.push(choice);
	}
	const standard = byName.get(needle);
	if (standard) hits.push(standardChoice(standard, tone));
	if (hits.length !== 1) return null;
	return hits[0].stored;
}

function scoreName(name: string, query: string): number | null {
	if (name === query) return 0;
	if (name.startsWith(query)) return 1;
	if (name.includes(query)) return 2;
	return null;
}
