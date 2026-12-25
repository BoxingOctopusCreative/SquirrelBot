<script lang="ts">
	import { Button, Card, Heading, P } from 'flowbite-svelte';
	import { untrack } from 'svelte';
	import { sendJSON, when } from '#lib/api';
	import Notice from '#lib/Notice.svelte';
	import PageIntro from '#lib/PageIntro.svelte';
	import type { Agent, AgentsPage } from '#lib/types';

	let { data }: { data: { connected: AgentsPage } } = $props();

	let url = $derived(data.connected.url);
	let agents = $state<Agent[]>(untrack(() => data.connected.agents));
	let notice = $state('');
	let removed = $state(false);
	let copied = $state(false);

	async function copy() {
		try {
			await navigator.clipboard.writeText(url);
			copied = true;
		} catch {
			copied = false;
		}
	}

	async function disconnect(agent: Agent) {
		notice = '';
		removed = false;
		try {
			await sendJSON(`/api/agents/${agent.id}`, 'DELETE');
			agents = agents.filter((item) => item.id !== agent.id);
			removed = true;
			notice = `${agent.clientName} is disconnected.`;
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not disconnect that agent.';
		}
	}
</script>

<svelte:head><title>AI Agents · SquirrelBot</title></svelte:head>

<main id="main" class="mx-auto max-w-3xl px-4 py-5 sm:p-6" tabindex="-1">
	<PageIntro title="AI Agents">
		<P>Connect an AI agent, such as Claude, and ask it to set up SquirrelBot for you. It can only open the servers you can open here.</P>
	</PageIntro>

	<Card size="xl" class="mb-6 flex-col gap-4 p-5">
		<Heading tag="h2" class="font-display text-xl font-semibold">Connect an Agent</Heading>
		<P>Add this address to your agent as a remote MCP server:</P>
		<div class="flex flex-wrap items-center gap-3">
			<code class="min-w-0 rounded bg-gray-100 px-3 py-2 text-sm break-all dark:bg-gray-700">{url}</code>
			<Button color="alternative" size="sm" type="button" onclick={copy}>{copied ? 'Copied' : 'Copy'}</Button>
		</div>
		<ul class="grid list-disc gap-2 pl-5 text-gray-900 dark:text-white">
			<li><b>Claude:</b> open Settings, then Connectors, and add a custom connector with this address.</li>
			<li><b>Claude Code:</b> run <code class="text-sm break-all">claude mcp add --transport http squirrelbot {url}</code>, then sign in with <code class="text-sm">/mcp</code>.</li>
			<li><b>Other apps:</b> look for remote or HTTP MCP servers. The app has to support signing in with OAuth.</li>
		</ul>
		<P>You choose whether the agent can change settings or only view them, then sign in with Discord. <a class="underline" href="/help/server#ai-agents">What an agent can do</a></P>
	</Card>

	<Heading tag="h2" class="mb-3 font-display text-xl font-semibold">Your Agents</Heading>
	{#if notice}<div class="mb-3"><Notice text={notice} ok={removed} /></div>{/if}
	{#if agents.length === 0}
		<P>No agents connected.</P>
	{:else}
		<ul class="grid gap-3">
			{#each agents as agent (agent.id)}
				<li>
					<Card size="xl" class="flex-row flex-wrap items-center justify-between gap-3 p-5">
						<div class="min-w-0">
							<P class="break-words"><b>{agent.clientName}</b> · {agent.canWrite ? 'Can view and change settings' : 'Can only view settings'}</P>
							<P size="sm">Connected {when(agent.createdAt)}.{agent.lastUsedAt ? ` Last used ${when(agent.lastUsedAt)}.` : ''}</P>
						</div>
						<Button color="red" size="sm" type="button" aria-label={`Disconnect ${agent.clientName}`} onclick={() => disconnect(agent)}>Disconnect</Button>
					</Card>
				</li>
			{/each}
		</ul>
	{/if}
</main>
