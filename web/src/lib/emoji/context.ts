import { getContext, setContext } from 'svelte';
import type { GuildEmoji } from '#lib/types';

export type GuildEmojiContext = () => {
	emojis: GuildEmoji[];
	serverName: string;
};

const key = Symbol('guild-emojis');

export function setGuildEmojis(getter: GuildEmojiContext) {
	setContext(key, getter);
}

export function getGuildEmojis(): GuildEmojiContext | undefined {
	return getContext<GuildEmojiContext | undefined>(key);
}
