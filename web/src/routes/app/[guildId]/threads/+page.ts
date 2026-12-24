import { getJSON } from '#lib/api';
import type { ThreadCleanupPage } from '#lib/types';

export async function load({ fetch, params }) {
	return { cleanup: await getJSON<ThreadCleanupPage>(fetch, `/api/guilds/${params.guildId}/thread-cleanup`) };
}
