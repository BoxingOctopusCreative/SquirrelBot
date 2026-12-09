<script lang="ts">
	import { A, Button, Card, Checkbox, Heading, P } from 'flowbite-svelte';
	import { refreshAll } from '$app/navigation';
	import { untrack } from 'svelte';
	import { sendJSON, when } from '#lib/api';
	import ChannelSelect from '#lib/ChannelSelect.svelte';
	import CreateChannel from '#lib/CreateChannel.svelte';
	import Field from '#lib/Field.svelte';
	import Notice from '#lib/Notice.svelte';
	import PageIntro from '#lib/PageIntro.svelte';
	import RoleSelect from '#lib/RoleSelect.svelte';
	import TextArea from '#lib/TextArea.svelte';
	import TextInput from '#lib/TextInput.svelte';
	import type { Bundle, Ticket, TicketChannel, TicketConfig } from '#lib/types';

	type LaneDraft = TicketChannel & { key: string };

	let { data }: { data: { bundle: Bundle; open: Ticket[]; closed: Ticket[] } } = $props();

	let nextKey = 1;
	let cfg = $state<TicketConfig>(untrack(() => ({ ...data.bundle.tickets, channels: data.bundle.tickets.channels ?? [] })));
	let lanes = $state<LaneDraft[]>(untrack(() => laneDrafts(data.bundle.tickets.channels)));
	let notice = $state('');
	let busy = $state(false);

	function laneDrafts(channels: TicketChannel[] | undefined): LaneDraft[] {
		const source = channels && channels.length > 0 ? channels : [blankLane()];
		return source.map((channel) => ({ ...channel, key: channel.id > 0 ? `lane-${channel.id}` : freshKey() }));
	}

	function blankLane(): TicketChannel {
		return { id: 0, name: '', purpose: '', enabled: true, categoryId: '', supportRoleId: '', logChannelId: '' };
	}

	function freshKey(): string {
		nextKey += 1;
		return `new-${nextKey}`;
	}

	function discordLink(channelId: string): string {
		return `https://discord.com/channels/${data.bundle.guild.id}/${channelId}`;
	}

	function claimLine(item: Ticket): string {
		return item.claimerName ? `Claimed by ${item.claimerName}` : 'Unclaimed';
	}

	function moveLane(index: number, delta: number) {
		const next = index + delta;
		if (next < 0 || next >= lanes.length) return;
		const current = lanes[index];
		lanes[index] = lanes[next];
		lanes[next] = current;
	}

	function addLane() {
		if (lanes.length >= 8) return;
		lanes.push({ ...blankLane(), key: freshKey() });
	}

	function removeLane(index: number) {
		lanes.splice(index, 1);
	}

	function ticketBody(): TicketConfig {
		const snap = $state.snapshot(cfg);
		return {
			...snap,
			channels: $state.snapshot(lanes).map((lane) => ({
				id: lane.id,
				name: lane.name,
				purpose: lane.purpose,
				enabled: lane.enabled,
				categoryId: lane.categoryId,
				supportRoleId: lane.supportRoleId,
				logChannelId: lane.logChannelId
			}))
		};
	}

	async function save(): Promise<boolean> {
		busy = true;
		notice = '';
		try {
			const saved = await sendJSON<TicketConfig>(`/api/guilds/${data.bundle.guild.id}/tickets`, 'PUT', ticketBody());
			cfg = { ...saved, channels: saved.channels ?? [] };
			lanes = laneDrafts(saved.channels);
			notice = 'Saved. Support tickets updated.';
			await refreshAll();
			return true;
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not save.';
			return false;
		} finally {
			busy = false;
		}
	}

	async function postPanel() {
		const ok = await save();
		if (!ok) return;
		busy = true;
		try {
			await sendJSON(`/api/guilds/${data.bundle.guild.id}/tickets/panel`, 'POST');
			notice = 'Message posted.';
		} catch (err) {
			const why = err instanceof Error ? err.message : 'Could not post.';
			notice = `Saved, but the panel was not posted. ${why}`;
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Support Tickets · SquirrelBot</title></svelte:head>
<PageIntro kicker="Help" title="Support Tickets">
	<P>
		A server can offer more than one ticket channel, and each one has a purpose. A member presses Open a ticket on the panel. A form asks for a subject and what they need. It can also include up to four files, such as screenshots. People in the ticket can attach files too. SquirrelBot opens a private channel for that member and the support role. Staff claim the ticket, then close it with a reason. Closing saves a transcript here, posts a copy in the transcript channel, and deletes the ticket channel ten seconds later. Reopen before then puts the ticket back. File names stay in the transcript. The files themselves are posted again in the transcript channel when one is set.
	</P>
</PageIntro>
<Card size="xl" class="mb-6 flex-col p-5">
	<form
		class="grid gap-4"
		onsubmit={(event) => {
			event.preventDefault();
			save();
		}}
	>
		<Checkbox bind:checked={cfg.enabled}>Support tickets on</Checkbox>
		{#if !cfg.enabled}<P>Turn this on before a member can open a ticket. Open tickets can still be claimed and closed.</P>{/if}
		<Field label="Panel channel" hint="The Open a ticket button is posted here. Members can read this channel.">
			<ChannelSelect channels={data.bundle.channels} bind:value={cfg.panelChannelId} />
		</Field>
		<CreateChannel
			guildId={data.bundle.guild.id}
			purpose="ticket-panel"
			label="Panel channel name"
			after="Save tickets to use it."
			oncreated={(channel) => {
				cfg.panelChannelId = channel.id;
			}}
		/>
		<Field label="Panel title">
			<TextInput bind:value={cfg.panelTitle} maxlength={80} required />
		</Field>
		<Field label="Panel message">
			<TextArea bind:value={cfg.panelBody} maxlength={800} required rows={6} />
		</Field>
		{#each lanes as lane, index (lane.key)}
			<Card size="xl" class="flex-col gap-4 border p-4">
				<Field label="Name">
					<TextInput bind:value={lane.name} maxlength={80} required />
				</Field>
				<Field label="Purpose">
					<TextArea bind:value={lane.purpose} maxlength={200} required rows={3} />
				</Field>
				<Checkbox bind:checked={lane.enabled}>Ticket channel on</Checkbox>
				{#if lane.enabled && (!lane.categoryId || !lane.supportRoleId)}
					<P>Choose a category and a support role before members can open this channel.</P>
				{/if}
				<Field label="Ticket category" hint="New tickets are channels under this category. A category holds 50 channels.">
					<ChannelSelect channels={data.bundle.categories} prefix="" bind:value={lane.categoryId} />
				</Field>
				<CreateChannel
					guildId={data.bundle.guild.id}
					purpose="ticket-category"
					kind="category"
					idSuffix={lane.key}
					label="Category name"
					after="Save tickets to use it."
					oncreated={(channel) => {
						lane.categoryId = channel.id;
					}}
				/>
				<Field
					label="Support role"
					hint="This role can see every ticket, claim it, and close it. The mod role and admin role from Welcome can do that too."
				>
					<RoleSelect roles={data.bundle.roles} bind:value={lane.supportRoleId} />
				</Field>
				<Field
					label="Transcript channel"
					hint="A copy of each closed ticket is posted here. Leave this empty to keep transcripts only in this dashboard. A channel you create here is hidden from members."
				>
					<ChannelSelect channels={data.bundle.channels} bind:value={lane.logChannelId} />
				</Field>
				<CreateChannel
					guildId={data.bundle.guild.id}
					purpose="ticket-log"
					idSuffix={lane.key}
					label="Transcript channel name"
					after="Save tickets to use it."
					oncreated={(channel) => {
						lane.logChannelId = channel.id;
					}}
				/>
				<div class="flex flex-wrap gap-2">
					<Button type="button" color="alternative" disabled={index === 0} onclick={() => moveLane(index, -1)}>Move Up</Button>
					<Button type="button" color="alternative" disabled={index === lanes.length - 1} onclick={() => moveLane(index, 1)}>Move Down</Button>
					<Button type="button" color="alternative" onclick={() => removeLane(index)}>Remove</Button>
				</div>
			</Card>
		{/each}
		<Button type="button" color="alternative" disabled={lanes.length >= 8} onclick={addLane}>Add a Ticket Channel</Button>
		<div class="flex flex-wrap items-center gap-3">
			<Button type="submit" disabled={busy}>Save Tickets</Button>
			<Button type="button" disabled={busy} onclick={postPanel}>Save and Post the Panel</Button>
			<Notice text={notice} />
		</div>
	</form>
</Card>

<section class="list mb-6 grid gap-3" aria-labelledby="open-tickets">
	<Heading id="open-tickets" tag="h2" class="font-display text-xl font-semibold">Open tickets</Heading>
	{#each data.open as item (item.id)}
		<Card size="xl" class="flex-col gap-2 p-4">
			<header class="flex items-baseline justify-between gap-3">
				<Heading tag="h3" class="font-display text-lg font-semibold">Ticket {item.number}: {item.subject}</Heading>
				<span class="font-mono text-sm text-gray-500">{when(item.createdAt)}</span>
			</header>
			{#if item.channelName}
				<P>{item.channelName}{#if item.channelPurpose}: {item.channelPurpose}{/if}</P>
			{/if}
			<P>{item.body}</P>
			<P class="font-mono text-sm">{item.openerName} · {claimLine(item)} · Open</P>
			{#if item.channelId}
				<P><A href={discordLink(item.channelId)} target="_blank" rel="noreferrer">Open ticket {item.number} in Discord</A></P>
			{/if}
		</Card>
	{:else}
		<P class="text-sm">No open tickets.</P>
	{/each}
</section>

<section class="list grid gap-3" aria-labelledby="closed-tickets">
	<Heading id="closed-tickets" tag="h2" class="font-display text-xl font-semibold">Closed tickets</Heading>
	{#each data.closed as item (item.id)}
		<Card size="xl" class="flex-col gap-2 p-4">
			<header class="flex items-baseline justify-between gap-3">
				<Heading tag="h3" class="font-display text-lg font-semibold">Ticket {item.number}: {item.subject}</Heading>
				<span class="font-mono text-sm text-gray-500">{when(item.closedAt || item.createdAt)}</span>
			</header>
			{#if item.channelName}
				<P>{item.channelName}{#if item.channelPurpose}: {item.channelPurpose}{/if}</P>
			{/if}
			<P>{item.body}</P>
			<P class="font-mono text-sm">
				{item.openerName} · {item.status === 'deleted' ? 'Channel deleted' : 'Closed'}
				{#if item.closedByName}· {item.closedByName}{/if}
			</P>
			{#if item.closeReason}<P>{item.closeReason}</P>{/if}
			{#if item.channelId && item.status !== 'deleted'}
				<P><A href={discordLink(item.channelId)} target="_blank" rel="noreferrer">Open ticket {item.number} in Discord</A></P>
			{/if}
			{#if item.transcript}
				<details class="rounded-lg border border-gray-200 p-3 dark:border-gray-600">
					<summary class="cursor-pointer font-medium">Transcript for ticket {item.number}</summary>
					<pre class="mt-3 font-mono text-sm whitespace-pre-wrap">{item.transcript}</pre>
				</details>
			{:else}
				<P class="text-sm">No transcript was saved.</P>
			{/if}
		</Card>
	{:else}
		<P class="text-sm">No closed tickets.</P>
	{/each}
</section>
