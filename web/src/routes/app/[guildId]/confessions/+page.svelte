<script lang="ts">
	import { Button, Card, Checkbox, Heading, P } from 'flowbite-svelte';
	import { refreshAll } from '$app/navigation';
	import { untrack } from 'svelte';
	import { sendJSON } from '#lib/api';
	import ChannelSelect from '#lib/ChannelSelect.svelte';
	import CreateChannel from '#lib/CreateChannel.svelte';
	import Field from '#lib/Field.svelte';
	import Notice from '#lib/Notice.svelte';
	import PageIntro from '#lib/PageIntro.svelte';
	import TextInput from '#lib/TextInput.svelte';
	import type { Bundle, ConfessionConfig, ConfessionRoom } from '#lib/types';

	let { data }: { data: { bundle: Bundle } } = $props();

	let enabled = $state(untrack(() => data.bundle.confessions.enabled));
	let toggleNotice = $state('');
	let toggleBusy = $state(false);

	let editing = $state<number | 'new' | null>(null);
	let name = $state('');
	let reviewChannelId = $state('');
	let channelId = $state('');
	let logChannelId = $state('');
	let roomNotice = $state('');
	let roomBusy = $state(false);

	const guildId = $derived(data.bundle.guild.id);
	const rooms = $derived(data.bundle.confessionRooms ?? []);

	function channelName(id: string): string {
		if (!id) return 'Not set';
		const found = data.bundle.channels.find((channel) => channel.id === id);
		return found ? `#${found.name}` : id;
	}

	function openNew() {
		editing = 'new';
		name = '';
		reviewChannelId = '';
		channelId = '';
		logChannelId = '';
		roomNotice = '';
	}

	function openRoom(room: ConfessionRoom) {
		editing = room.id;
		name = room.name;
		reviewChannelId = room.reviewChannelId;
		channelId = room.channelId;
		logChannelId = room.logChannelId;
		roomNotice = '';
	}

	function closeEditor() {
		editing = null;
		roomNotice = '';
	}

	async function saveToggle() {
		toggleBusy = true;
		toggleNotice = '';
		try {
			const saved = await sendJSON<ConfessionConfig>(`/api/guilds/${guildId}/confessions`, 'PUT', { enabled });
			enabled = saved.enabled;
			toggleNotice = 'Saved. Confessions updated.';
			await refreshAll();
		} catch (err) {
			toggleNotice = err instanceof Error ? err.message : 'Could not save.';
		} finally {
			toggleBusy = false;
		}
	}

	async function saveRoom(event: SubmitEvent) {
		event.preventDefault();
		if (editing === null) return;
		roomBusy = true;
		roomNotice = '';
		try {
			const path = editing === 'new' ? `/api/guilds/${guildId}/confessions/rooms` : `/api/guilds/${guildId}/confessions/rooms/${editing}`;
			const method = editing === 'new' ? 'POST' : 'PUT';
			const saved = await sendJSON<ConfessionRoom>(path, method, {
				name,
				reviewChannelId,
				channelId,
				logChannelId
			});
			await refreshAll();
			editing = saved.id;
			name = saved.name;
			reviewChannelId = saved.reviewChannelId;
			channelId = saved.channelId;
			logChannelId = saved.logChannelId;
			roomNotice = 'Saved. Confession room updated.';
		} catch (err) {
			roomNotice = err instanceof Error ? err.message : 'Could not save.';
		} finally {
			roomBusy = false;
		}
	}

	async function deleteRoom() {
		if (editing === null || editing === 'new') return;
		roomBusy = true;
		roomNotice = '';
		try {
			await sendJSON(`/api/guilds/${guildId}/confessions/rooms/${editing}`, 'DELETE');
			await refreshAll();
			closeEditor();
		} catch (err) {
			roomNotice = err instanceof Error ? err.message : 'Could not delete.';
		} finally {
			roomBusy = false;
		}
	}
</script>

<svelte:head><title>Confessions · SquirrelBot</title></svelte:head>
<PageIntro kicker="Community" title="Confessions">
	<P>
		Add one or more confession rooms, each with its own review channel, confessions channel, and log channel. Saving a room's confessions channel posts Submit a confession!, Submit a poll!, and Reply there. Each submission lands in that room's review channel and tags the mod role. Moderators approve or reject it there. Approved notes are posted without the author's name, and the buttons stay on the newest post. The room's log channel keeps each decision, including who sent it.
	</P>
</PageIntro>

<Card size="xl" class="mb-6 flex-col gap-4 p-5">
	<Checkbox bind:checked={enabled}>Confessions on</Checkbox>
	{#if !enabled}<P>Turn this on before members can submit a confession. Waiting notes can still be approved or rejected.</P>{/if}
	<div class="flex flex-wrap items-center gap-3">
		<Button type="button" disabled={toggleBusy} onclick={saveToggle}>Save</Button>
		<Notice text={toggleNotice} />
	</div>
</Card>

{#if editing !== null}
	<Card size="xl" class="mb-6 flex-col gap-4 p-5">
		<Heading tag="h2" class="text-xl font-semibold">{editing === 'new' ? 'New Confession Room' : 'Edit Confession Room'}</Heading>
		<form class="grid gap-4" onsubmit={saveRoom}>
			<Field label="Room name" hint="A short name for this confession room, such as General or Venting.">
				<TextInput bind:value={name} maxlength={80} placeholder="Confessions" required />
			</Field>
			<Field label="Review channel" hint="Each confession tags the mod role from Welcome. A channel you create here is hidden from members. The mod role and admin role from Welcome can read it.">
				<ChannelSelect channels={data.bundle.channels} bind:value={reviewChannelId} />
			</Field>
			<CreateChannel
				{guildId}
				purpose="confession-review"
				after="Save the room to use it."
				oncreated={(channel) => { reviewChannelId = channel.id; }}
			/>
			<Field label="Confessions channel" hint="Approved confessions are posted here. Saving posts Submit a confession!, Submit a poll!, and Reply in this channel. A channel you create here stays visible to members.">
				<ChannelSelect channels={data.bundle.channels} bind:value={channelId} />
			</Field>
			<CreateChannel
				{guildId}
				purpose="confessions"
				after="Save the room to use it."
				oncreated={(channel) => { channelId = channel.id; }}
			/>
			<Field label="Log channel" hint="Approved and rejected confessions are recorded here, including who sent them. A channel you create here is hidden from members.">
				<ChannelSelect channels={data.bundle.channels} bind:value={logChannelId} />
			</Field>
			<CreateChannel
				{guildId}
				purpose="confession-log"
				after="Save the room to use it."
				oncreated={(channel) => { logChannelId = channel.id; }}
			/>
			<div class="flex flex-wrap items-center gap-3">
				<Button type="submit" disabled={roomBusy}>{editing === 'new' ? 'Create Room' : 'Save Room'}</Button>
				<Button color="alternative" type="button" disabled={roomBusy} onclick={closeEditor}>Close</Button>
				{#if editing !== 'new'}
					<Button color="red" type="button" disabled={roomBusy} onclick={deleteRoom}>Delete Room</Button>
				{/if}
				<Notice text={roomNotice} />
			</div>
		</form>
	</Card>
{/if}

<div class="mb-4 flex items-center justify-between gap-3">
	<Heading tag="h2" class="text-xl font-semibold">Confession Rooms</Heading>
	<Button type="button" onclick={openNew}>New Confession Room</Button>
</div>

<section class="grid gap-3">
	{#each rooms as room (room.id)}
		<Card size="xl" class="flex-row flex-wrap items-center justify-between gap-3 p-4">
			<div class="grid gap-1">
				<strong>{room.name}</strong>
				<P class="text-sm">
					Review: {channelName(room.reviewChannelId)} · Confessions: {channelName(room.channelId)} · Log: {channelName(room.logChannelId)}
				</P>
			</div>
			<Button color="alternative" size="sm" type="button" onclick={() => openRoom(room)}>Edit</Button>
		</Card>
	{:else}
		<Card size="xl" class="p-5">
			<P class="text-sm">No confession rooms yet. Create one to set a review channel, confessions channel, and log channel.</P>
		</Card>
	{/each}
</section>
