import { getJSON } from '#lib/api';
import type { AgentsPage } from '#lib/types';

export async function load({ fetch }) {
	return { connected: await getJSON<AgentsPage>(fetch, '/api/agents') };
}
