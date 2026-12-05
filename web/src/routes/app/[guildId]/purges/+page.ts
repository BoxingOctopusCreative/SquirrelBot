import { getJSON } from '#lib/api';
import type { ChannelPurge, MessageLifetime, SelfDestruct } from '#lib/types';

export async function load({ fetch, params }) {
	const body = await getJSON<{
		enabled: boolean;
		schedules: ChannelPurge[];
		lifetimes: MessageLifetime[];
		selfDestructs: SelfDestruct[];
	}>(fetch, `/api/guilds/${params.guildId}/purges`);
	return { schedules: body.schedules, lifetimes: body.lifetimes, selfDestructs: body.selfDestructs };
}
