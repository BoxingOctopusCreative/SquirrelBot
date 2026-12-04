import { getJSON } from '#lib/api';
import type { ChannelPurge, MessageLifetime } from '#lib/types';

export async function load({ fetch, params }) {
	const body = await getJSON<{ enabled: boolean; schedules: ChannelPurge[]; lifetimes: MessageLifetime[] }>(
		fetch,
		`/api/guilds/${params.guildId}/purges`
	);
	return { schedules: body.schedules, lifetimes: body.lifetimes };
}
