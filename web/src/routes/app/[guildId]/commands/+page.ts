import { getJSON } from '#lib/api';
import type { AssistantInfo, CustomCommand } from '#lib/types';

export async function load({ fetch, params }) {
	const [body, assistant] = await Promise.all([
		getJSON<{ commands: CustomCommand[] }>(fetch, `/api/guilds/${params.guildId}/commands`),
		getJSON<AssistantInfo>(fetch, `/api/guilds/${params.guildId}/commands/assistant`)
	]);
	return { commands: body.commands, assistant };
}
