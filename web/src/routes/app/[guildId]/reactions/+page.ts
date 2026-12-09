import { getJSON } from '#lib/api';
import type { ReactionSet } from '#lib/types';

export async function load({ fetch, params }) {
	const body = await getJSON<{ sets: ReactionSet[] }>(fetch, `/api/guilds/${params.guildId}/reaction-roles`);
	return { sets: body.sets };
}
