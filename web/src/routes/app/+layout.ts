import { getJSON } from '#lib/api';
import type { GuildSummary, Me } from '#lib/types';

export async function load({ fetch }) {
	const [me, listed] = await Promise.all([
		getJSON<Me>(fetch, '/api/me'),
		getJSON<{ guilds: GuildSummary[] }>(fetch, '/api/guilds')
	]);
	return { me, guilds: listed.guilds };
}
