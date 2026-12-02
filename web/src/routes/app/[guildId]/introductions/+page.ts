import { getJSON } from '#lib/api';

export type Introductions = {
	enabled: boolean;
	channelName: string;
	channelId: string;
	categoryId: string;
	template: string;
	channelMissing: boolean;
};

export async function load({ fetch, params }) {
	const introductions = await getJSON<Introductions>(fetch, `/api/guilds/${params.guildId}/introductions`);
	return { introductions };
}
