<script lang="ts">
	import { Button, Card, Checkbox, P } from 'flowbite-svelte';
	import { untrack } from 'svelte';
	import { sendJSON, when } from '#lib/api';
	import ChannelSelect from '#lib/ChannelSelect.svelte';
	import ChoiceSelect from '#lib/ChoiceSelect.svelte';
	import Field from '#lib/Field.svelte';
	import Notice from '#lib/Notice.svelte';
	import PageIntro from '#lib/PageIntro.svelte';
	import PurgePreview from '#lib/PurgePreview.svelte';
	import TextInput from '#lib/TextInput.svelte';
	import type { Bundle, ChannelPurge, MessageLifetime, SelfDestruct } from '#lib/types';

	let {
		data
	}: {
		data: { bundle: Bundle; schedules: ChannelPurge[]; lifetimes: MessageLifetime[]; selfDestructs: SelfDestruct[] };
	} = $props();

	let purgeOn = $state(untrack(() => data.bundle.guild.purgeEnabled));
	let schedules = $state<ChannelPurge[]>(untrack(() => data.schedules));
	let lifetimes = $state<MessageLifetime[]>(untrack(() => data.lifetimes));
	let lifetimeChannelId = $state(untrack(() => data.bundle.channels[0]?.id ?? ''));
	let lifetimePreset = $state('1h');
	let lifetimeNotice = $state('');
	let lifetimeBusy = $state(false);
	let selfDestructs = $state<SelfDestruct[]>(untrack(() => data.selfDestructs));
	let destructChannelId = $state(untrack(() => data.bundle.channels[0]?.id ?? ''));
	let destructPreset = $state('1h');
	let destructNotice = $state('');
	let destructBusy = $state(false);
	let channelId = $state(untrack(() => data.bundle.channels[0]?.id ?? ''));
	let preset = $state('1h');
	let cron = $state('*/15 * * * *');
	let editId = $state('');
	let editPreset = $state('1h');
	let editCron = $state('*/15 * * * *');
	let toggleNotice = $state('');
	let notice = $state('');
	let editNotice = $state('');
	let editNoticeId = $state('');
	let busy = $state(false);
	let editBusy = $state(false);

	const intervals = [
		{ value: '1h', name: '1 hour' },
		{ value: '4h', name: '4 hours' },
		{ value: '12h', name: '12 hours' },
		{ value: '24h', name: '24 hours' },
		{ value: '7d', name: '7 days' },
		{ value: 'custom', name: 'Custom' }
	];

	const presetLabels: Record<string, string> = {
		'1h': '1 hour',
		'4h': '4 hours',
		'12h': '12 hours',
		'24h': '24 hours',
		'7d': '7 days'
	};

	const lifetimeOptions = [
		{ value: '15m', name: '15 minutes' },
		{ value: '1h', name: '1 hour' },
		{ value: '4h', name: '4 hours' },
		{ value: '24h', name: '24 hours' },
		{ value: '7d', name: '7 days' }
	];

	function lifetimeLabel(item: MessageLifetime | SelfDestruct): string {
		return lifetimeOptions.find((option) => option.value === item.preset)?.name ?? item.preset;
	}

	function intervalLabel(item: ChannelPurge): string {
		if (item.preset && presetLabels[item.preset]) return presetLabels[item.preset];
		if (item.cron) return item.cron;
		const minutes = Math.round(item.intervalSeconds / 60);
		return minutes === 1 ? '1 minute' : `${minutes} minutes`;
	}

	function channelName(id: string): string {
		return data.bundle.channels.find((channel) => channel.id === id)?.name ?? id;
	}

	async function reload() {
		const listed = await sendJSON<{
			enabled: boolean;
			schedules: ChannelPurge[];
			lifetimes: MessageLifetime[];
			selfDestructs: SelfDestruct[];
		}>(`/api/guilds/${data.bundle.guild.id}/purges`, 'GET');
		purgeOn = listed.enabled;
		schedules = listed.schedules;
		lifetimes = listed.lifetimes;
		selfDestructs = listed.selfDestructs;
	}

	async function saveSelfDestruct() {
		destructBusy = true;
		destructNotice = '';
		try {
			await sendJSON(`/api/guilds/${data.bundle.guild.id}/purges/self-destruct`, 'POST', {
				channelId: destructChannelId,
				preset: destructPreset
			});
			await reload();
			destructNotice = 'Saved. Self-destruct timer updated.';
		} catch (err) {
			destructNotice = err instanceof Error ? err.message : 'Could not save.';
		} finally {
			destructBusy = false;
		}
	}

	async function removeSelfDestruct(id: string) {
		destructNotice = '';
		try {
			await sendJSON(`/api/guilds/${data.bundle.guild.id}/purges/self-destruct/${id}`, 'DELETE');
			await reload();
			destructNotice = 'Saved. Self-destruct timer removed.';
		} catch (err) {
			destructNotice = err instanceof Error ? err.message : 'Could not remove that self-destruct timer.';
		}
	}

	async function saveLifetime() {
		lifetimeBusy = true;
		lifetimeNotice = '';
		try {
			await sendJSON(`/api/guilds/${data.bundle.guild.id}/purges/lifetimes`, 'POST', {
				channelId: lifetimeChannelId,
				preset: lifetimePreset
			});
			await reload();
			lifetimeNotice = 'Saved. Message lifetime updated.';
		} catch (err) {
			lifetimeNotice = err instanceof Error ? err.message : 'Could not save.';
		} finally {
			lifetimeBusy = false;
		}
	}

	async function removeLifetime(id: string) {
		lifetimeNotice = '';
		try {
			await sendJSON(`/api/guilds/${data.bundle.guild.id}/purges/lifetimes/${id}`, 'DELETE');
			await reload();
			lifetimeNotice = 'Saved. Message lifetime removed.';
		} catch (err) {
			lifetimeNotice = err instanceof Error ? err.message : 'Could not remove that message lifetime.';
		}
	}

	async function saveToggle() {
		toggleNotice = '';
		try {
			await sendJSON(`/api/guilds/${data.bundle.guild.id}/purges/enabled`, 'PUT', { enabled: purgeOn });
			await reload();
			toggleNotice = 'Saved. Timed purge updated.';
		} catch (err) {
			toggleNotice = err instanceof Error ? err.message : 'Could not save.';
		}
	}

	function edit(item: ChannelPurge) {
		editId = item.channelId;
		editNotice = '';
		editNoticeId = '';
		if (item.preset && presetLabels[item.preset]) {
			editPreset = item.preset;
			editCron = '*/15 * * * *';
		} else {
			editPreset = 'custom';
			editCron = item.cron;
		}
	}

	async function saveSchedule() {
		busy = true;
		notice = '';
		try {
			const body =
				preset === 'custom'
					? { channelId, cron }
					: { channelId, preset };
			await sendJSON(`/api/guilds/${data.bundle.guild.id}/purges`, 'POST', body);
			await reload();
			notice = 'Saved. Schedule updated.';
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not save.';
		} finally {
			busy = false;
		}
	}

	async function saveEdit() {
		editBusy = true;
		editNotice = '';
		try {
			const body =
				editPreset === 'custom'
					? { channelId: editId, cron: editCron }
					: { channelId: editId, preset: editPreset };
			await sendJSON(`/api/guilds/${data.bundle.guild.id}/purges`, 'POST', body);
			const saved = editId;
			await reload();
			editId = '';
			editNoticeId = saved;
			editNotice = 'Saved. Schedule updated.';
		} catch (err) {
			editNoticeId = editId;
			editNotice = err instanceof Error ? err.message : 'Could not save.';
		} finally {
			editBusy = false;
		}
	}

	async function remove(id: string) {
		notice = '';
		try {
			await sendJSON(`/api/guilds/${data.bundle.guild.id}/purges/${id}`, 'DELETE');
			if (id === editId) editId = '';
			await reload();
			notice = 'Saved. Schedule removed.';
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not remove that schedule.';
		}
	}
</script>

<svelte:head><title>Timed Channel Purge · SquirrelBot</title></svelte:head>
<PageIntro kicker="Moderation" title="Timed Channel Purge">
	<P>Wipe a text channel on a repeating interval, delete each message a set time after it's posted, or give every new post a self-destruct timer. Messages older than 14 days stay.</P>
</PageIntro>

<Card size="xl" class="mb-6 flex-col gap-4 p-5">
	<Checkbox bind:checked={purgeOn}>Timed purge on</Checkbox>
	{#if !purgeOn}
		<P>Turn this on to wipe scheduled channels, delete expired messages, and run self-destruct timers. Saved settings stay, and they don't run while this is off.</P>
	{/if}
	<div class="flex flex-wrap items-center gap-3">
		<Button type="button" onclick={saveToggle}>Save</Button>
		<Notice text={toggleNotice} />
	</div>
</Card>

<Card size="xl" class="mb-6 flex-col gap-4 p-5">
	<form
		class="grid gap-4"
		onsubmit={(event) => {
			event.preventDefault();
			saveSchedule();
		}}
	>
		<Field label="Channel">
			<ChannelSelect channels={data.bundle.channels} bind:value={channelId} allowEmpty={false} />
		</Field>
		<Field label="Interval">
			<ChoiceSelect options={intervals} bind:value={preset} />
		</Field>
		{#if preset === 'custom'}
			<Field label="Cron schedule">
				<TextInput
					bind:value={cron}
					maxlength={256}
					required
					placeholder="*/15 * * * *"
					spellcheck="false"
					autocapitalize="off"
					autocomplete="off"
					class="font-mono"
				/>
			</Field>
			<PurgePreview guildId={data.bundle.guild.id} {cron} />
		{/if}
		<div class="flex flex-wrap items-center gap-3">
			<Button type="submit" disabled={busy || channelId === ''}>Save Schedule</Button>
			<Notice text={notice} />
		</div>
		{#if preset === 'custom'}
			<hr class="cron-rule" />
			{@render cronGlossary()}
		{/if}
	</form>
</Card>

{#if schedules.length > 0}
	<ul class="grid gap-3">
		{#each schedules as item (item.channelId)}
			<li>
				<Card size="xl" class="flex-col gap-2 p-5">
					<P><b>#{channelName(item.channelId)}</b> · {intervalLabel(item)}</P>
					{#if item.state === 'paused'}
						<P>Paused</P>
					{:else if item.state === 'running'}
						<P>Wipe in progress</P>
					{:else if item.state === 'missing'}
						<P>That channel is gone.</P>
					{:else}
						<P>Next wipe: {when(item.nextRunAt)}</P>
						{#if item.cron && item.upcoming.length > 1}
							<P>After that: {item.upcoming.slice(1).map((at) => when(at)).join(', ')}</P>
						{/if}
					{/if}
					{#if item.lastRunAt}
						<P>Last wipe: {when(item.lastRunAt)}. Removed {item.removed}. Skipped {item.skipped}.</P>
					{/if}
					{#if item.error}<P>{item.error}</P>{/if}
					{#if editId === item.channelId}
						<form
							class="grid gap-4"
							onsubmit={(event) => {
								event.preventDefault();
								saveEdit();
							}}
						>
							<Field label="Interval">
								<ChoiceSelect options={intervals} bind:value={editPreset} />
							</Field>
							{#if editPreset === 'custom'}
								<Field label="Cron schedule">
									<TextInput
										bind:value={editCron}
										maxlength={256}
										required
										placeholder="*/15 * * * *"
										spellcheck="false"
										autocapitalize="off"
										autocomplete="off"
										class="font-mono"
									/>
								</Field>
								<PurgePreview guildId={data.bundle.guild.id} cron={editCron} />
							{/if}
							<div class="flex flex-wrap items-center gap-3">
								<Button size="sm" type="submit" disabled={editBusy}>Update Schedule</Button>
								<Button color="alternative" size="sm" type="button" onclick={() => (editId = '')}>Cancel</Button>
							</div>
							{#if editPreset === 'custom'}
								<hr class="cron-rule" />
								{@render cronGlossary()}
							{/if}
						</form>
					{/if}
					<div class="flex flex-wrap items-center gap-2">
						{#if editId !== item.channelId}
							<Button color="alternative" size="sm" type="button" onclick={() => edit(item)}>Edit</Button>
						{/if}
						<Button color="red" size="sm" type="button" onclick={() => remove(item.channelId)}>Remove</Button>
						{#if editNoticeId === item.channelId}<Notice text={editNotice} />{/if}
					</div>
				</Card>
			</li>
		{/each}
	</ul>
{/if}

<Card size="xl" class="mt-6 mb-6 flex-col gap-4 p-5">
	<h2 class="lifetime-title">Message Lifetime</h2>
	<P>Delete each message a set time after it's posted. Every message has its own clock, and messages already in the channel count too.</P>
	<form
		class="grid gap-4"
		onsubmit={(event) => {
			event.preventDefault();
			saveLifetime();
		}}
	>
		<Field label="Channel">
			<ChannelSelect channels={data.bundle.channels} bind:value={lifetimeChannelId} allowEmpty={false} />
		</Field>
		<Field label="Messages last">
			<ChoiceSelect options={lifetimeOptions} bind:value={lifetimePreset} />
		</Field>
		<div class="flex flex-wrap items-center gap-3">
			<Button type="submit" disabled={lifetimeBusy || lifetimeChannelId === ''}>Save Lifetime</Button>
			<Notice text={lifetimeNotice} />
		</div>
	</form>
</Card>

{#if lifetimes.length > 0}
	<ul class="grid gap-3">
		{#each lifetimes as item (item.channelId)}
			<li>
				<Card size="xl" class="flex-col gap-2 p-5">
					<P><b>#{channelName(item.channelId)}</b> · messages last {lifetimeLabel(item)}</P>
					{#if item.state === 'paused'}
						<P>Paused</P>
					{:else if item.state === 'missing'}
						<P>That channel is gone.</P>
					{:else if item.lastSweepAt}
						<P>Last check: {when(item.lastSweepAt)}. Removed {item.removed} so far.</P>
					{:else}
						<P>First check within a minute.</P>
					{/if}
					{#if item.error && item.state !== 'missing'}<P>{item.error}</P>{/if}
					<div class="flex flex-wrap items-center gap-2">
						<Button color="red" size="sm" type="button" onclick={() => removeLifetime(item.channelId)}>Remove</Button>
					</div>
				</Card>
			</li>
		{/each}
	</ul>
{/if}

<Card size="xl" class="mt-6 mb-6 flex-col gap-4 p-5">
	<h2 class="lifetime-title">Self-Destructing Posts</h2>
	<P>Every new post gets its own timer when it's posted. Posts already in the channel share one timer that starts when you save. A later change only affects new posts.</P>
	<form
		class="grid gap-4"
		onsubmit={(event) => {
			event.preventDefault();
			saveSelfDestruct();
		}}
	>
		<Field label="Channel">
			<ChannelSelect channels={data.bundle.channels} bind:value={destructChannelId} allowEmpty={false} />
		</Field>
		<Field label="Self-destruct after">
			<ChoiceSelect options={lifetimeOptions} bind:value={destructPreset} />
		</Field>
		<div class="flex flex-wrap items-center gap-3">
			<Button type="submit" disabled={destructBusy || destructChannelId === ''}>Save Timer</Button>
			<Notice text={destructNotice} />
		</div>
	</form>
</Card>

{#if selfDestructs.length > 0}
	<ul class="grid gap-3">
		{#each selfDestructs as item (item.channelId)}
			<li>
				<Card size="xl" class="flex-col gap-2 p-5">
					<P><b>#{channelName(item.channelId)}</b> · posts self-destruct after {lifetimeLabel(item)}</P>
					{#if item.state === 'paused'}
						<P>Paused. New posts don't get a timer while timed purge is off.</P>
					{:else if item.state === 'missing'}
						<P>That channel is gone.</P>
					{:else}
						<P>Waiting: {item.waiting}. Removed {item.removed} so far.</P>
						{#if item.backlogAt}
							<P>Posts from before you saved self-destruct at {when(item.backlogAt)}.</P>
						{/if}
					{/if}
					{#if item.error && item.state !== 'missing'}<P>{item.error}</P>{/if}
					<div class="flex flex-wrap items-center gap-2">
						<Button color="red" size="sm" type="button" onclick={() => removeSelfDestruct(item.channelId)}>Remove</Button>
					</div>
				</Card>
			</li>
		{/each}
	</ul>
{/if}

{#snippet cronGlossary()}
	<section class="cron-help">
		<h2>Cron Format Help</h2>
		<p>Five fields, in order: minute, hour, day of month, month, day of week. Hours are UTC.</p>
		<p>A custom schedule runs at set times on the UTC clock. It doesn't count from when you save, so the first wipe can come sooner than the gap between wipes. <code>*/15</code> runs at :00, :15, :30, and :45 past each hour.</p>
		<dl>
			<div><dt><code>*</code></dt><dd>any value</dd></div>
			<div><dt><code>,</code></dt><dd>a list, such as 1,15</dd></div>
			<div><dt><code>-</code></dt><dd>a range, such as 1-5</dd></div>
			<div><dt><code>/</code></dt><dd>a step, such as */15</dd></div>
		</dl>
		<p>Minutes are 0-59. Hours are 0-23. Days of the month are 1-31. Months are 1-12 or JAN-DEC. Days of the week are 0-7 or SUN-SAT. Both 0 and 7 are Sunday.</p>
		<p>If you set both the day of the month and the day of the week, the schedule runs when either one matches.</p>
		<p>The shortest schedule is once a minute (<code>* * * * *</code>). A schedule also has to run at least once every 30 days.</p>
		<p><code>*/15 * * * *</code> every 15 minutes. <code>0 9 * * 1-5</code> weekdays at 09:00 UTC.</p>
	</section>
{/snippet}

<style>
	.lifetime-title {
		margin: 0;
		color: var(--color-lichen);
		font-size: 1.05rem;
	}
	.cron-rule {
		border: 0;
		border-top: 1px solid var(--color-line);
		margin: 0;
		width: 100%;
	}
	.cron-help {
		display: grid;
		gap: 0.45rem;
		padding: 0.9rem 1rem;
		border: 1px solid var(--color-line);
		border-radius: 0.6rem;
		background: color-mix(in srgb, var(--color-night) 8%, transparent);
		color: var(--color-mist);
		font-size: 0.9rem;
		font-weight: 400;
	}
	.cron-help h2 {
		margin: 0;
		color: var(--color-lichen);
		font-size: 1.05rem;
	}
	.cron-help code {
		font-family: var(--font-mono);
		font-size: 0.85em;
	}
	.cron-help dl {
		margin: 0;
		display: grid;
		gap: 0.2rem;
	}
	.cron-help dl div {
		display: grid;
		grid-template-columns: 2.5rem 1fr;
		gap: 0.35rem;
	}
	.cron-help dd {
		margin: 0;
	}
</style>
