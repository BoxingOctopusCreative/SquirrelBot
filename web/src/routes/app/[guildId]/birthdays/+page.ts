import { getJSON } from '#lib/api';
import type { BirthdayConfig, BirthdayEntry } from '#lib/types';

export async function load({ fetch, params }) {
	const body = await getJSON<{ config: BirthdayConfig; entries: BirthdayEntry[] }>(
		fetch,
		`/api/guilds/${params.guildId}/birthdays`
	);
	return {
		config: body.config,
		entries: body.entries ?? []
	};
}
