<script lang="ts">
	import { Button, Card, Checkbox, P } from 'flowbite-svelte';
	import { untrack } from 'svelte';
	import { sendJSON, when } from '#lib/api';
	import ChannelSelect from '#lib/ChannelSelect.svelte';
	import ChoiceSelect from '#lib/ChoiceSelect.svelte';
	import Field from '#lib/Field.svelte';
	import Notice from '#lib/Notice.svelte';
	import PageIntro from '#lib/PageIntro.svelte';
	import TextInput from '#lib/TextInput.svelte';
	import type { Bundle, ThreadAction, ThreadCleanup, ThreadCleanupPage } from '#lib/types';

	let { data }: { data: { bundle: Bundle; cleanup: ThreadCleanupPage } } = $props();

	const kinds: Record<number, string> = { 5: 'announcements', 15: 'forum', 16: 'media' };
	const idleOptions = [
		{ value: '1d', name: '1 day' },
		{ value: '3d', name: '3 days' },
		{ value: '7d', name: '7 days' },
		{ value: '14d', name: '14 days' },
		{ value: '30d', name: '30 days' },
		{ value: '90d', name: '90 days' },
		{ value: 'custom', name: 'Custom' }
	];
	const actionOptions: { value: ThreadAction; name: string }[] = [
		{ value: 'archive', name: 'Archive' },
		{ value: 'close', name: 'Close' },
		{ value: 'delete', name: 'Delete' }
	];
	const actionHelp: Record<ThreadAction, string> = {
		archive: 'Hides the thread. Anyone can bring it back by posting in it.',
		close: 'Archives and locks the thread. People can still read it, and only moderators can reopen it. Includes threads Discord already archived.',
		delete: 'Removes the thread and everything in it, including threads Discord already archived. This can\'t be undone.'
	};
	const done: Record<ThreadAction, string> = { archive: 'Archived', close: 'Closed', delete: 'Deleted' };

	let base = $derived(`/api/guilds/${data.bundle.guild.id}/thread-cleanup`);
	let channels = $derived(
		data.cleanup.channels.map((channel) => ({
			...channel,
			name: kinds[channel.type] ? `${channel.name} (${kinds[channel.type]})` : channel.name
		}))
	);
	let enabled = $state(untrack(() => data.cleanup.enabled));
	let rules = $state<ThreadCleanup[]>(untrack(() => data.cleanup.rules));
	let channelId = $state(untrack(() => data.cleanup.channels[0]?.id ?? ''));
	let idle = $state('7d');
	let customIdle = $state('');
	let action = $state<ThreadAction>('archive');
	let confirmDelete = $state(false);
	let toggleNotice = $state('');
	let notice = $state('');
	let busy = $state(false);

	let existing = $derived(rules.find((rule) => rule.channelId === channelId));

	function channelName(id: string): string {
		return channels.find((channel) => channel.id === id)?.name ?? id;
	}

	async function reload() {
		const page = await sendJSON<ThreadCleanupPage>(base, 'GET');
		enabled = page.enabled;
		rules = page.rules;
	}

	async function saveToggle() {
		toggleNotice = '';
		try {
			await sendJSON(`${base}/enabled`, 'PUT', { enabled });
			await reload();
			toggleNotice = 'Saved. Thread cleanup updated.';
		} catch (err) {
			toggleNotice = err instanceof Error ? err.message : 'Could not save.';
		}
	}

	function edit(rule: ThreadCleanup) {
		channelId = rule.channelId;
		action = rule.action;
		confirmDelete = false;
		notice = '';
		const preset = idleOptions.find((option) => option.name === rule.idleLabel);
		idle = preset?.value ?? 'custom';
		customIdle = preset ? '' : rule.idle;
		document.getElementById('cleanup-rule')?.scrollIntoView({ block: 'center' });
	}

	async function save() {
		busy = true;
		notice = '';
		try {
			await sendJSON(base, 'POST', { channelId, idle: idle === 'custom' ? customIdle : idle, action });
			await reload();
			confirmDelete = false;
			notice = 'Saved. Rule updated.';
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not save.';
		} finally {
			busy = false;
		}
	}

	async function remove(id: string) {
		notice = '';
		try {
			await sendJSON(`${base}/${id}`, 'DELETE');
			await reload();
			notice = 'Saved. Rule removed.';
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not remove that rule.';
		}
	}
</script>

<svelte:head><title>Thread Cleanup · SquirrelBot</title></svelte:head>
<PageIntro kicker="Moderation" title="Thread Cleanup">
	<P>Archive, close, or delete threads and forum posts that nobody has posted in for a while. Pinned forum posts are left alone.</P>
</PageIntro>

<Card size="xl" class="mb-6 flex-col gap-4 p-5">
	<Checkbox bind:checked={enabled}>Thread cleanup on</Checkbox>
	{#if !enabled}
		<P>Saved rules stay, and they don't run while this is off.</P>
	{/if}
	<div class="flex flex-wrap items-center gap-3">
		<Button type="button" onclick={saveToggle}>Save</Button>
		<Notice text={toggleNotice} />
	</div>
</Card>

<Card size="xl" class="mb-6 flex-col gap-4 p-5">
	<form
		id="cleanup-rule"
		class="grid gap-4"
		onsubmit={(event) => {
			event.preventDefault();
			save();
		}}
	>
		<Field label="Channel or forum">
			<ChannelSelect {channels} bind:value={channelId} allowEmpty={false} />
		</Field>
		<Field label="Idle for">
			<ChoiceSelect options={idleOptions} bind:value={idle} />
		</Field>
		{#if idle === 'custom'}
			<Field label="Custom idle time">
				<TextInput bind:value={customIdle} maxlength={20} required placeholder="36h, 10d, or 2w" autocomplete="off" />
			</Field>
		{/if}
		<Field label="Then">
			<ChoiceSelect options={actionOptions} bind:value={action} />
		</Field>
		<P>{actionHelp[action]}</P>
		{#if action === 'delete'}
			<Checkbox bind:checked={confirmDelete}>I understand deleted threads can't be recovered</Checkbox>
		{/if}
		{#if existing}
			<P>This replaces the rule already saved for #{channelName(channelId)}.</P>
		{/if}
		<div class="flex flex-wrap items-center gap-3">
			<Button type="submit" disabled={busy || channelId === '' || (action === 'delete' && !confirmDelete)}>Save Rule</Button>
			<Notice text={notice} />
		</div>
	</form>
</Card>

{#if rules.length > 0}
	<ul class="grid gap-3">
		{#each rules as rule (rule.channelId)}
			<li>
				<Card size="xl" class="flex-col gap-2 p-5">
					<P><b>#{channelName(rule.channelId)}</b> · {rule.action} after {rule.idleLabel} idle</P>
					{#if rule.state === 'paused'}
						<P>Paused</P>
					{:else if rule.state === 'missing'}
						<P>That channel is gone.</P>
					{:else if rule.lastSweepAt}
						<P>Last check: {when(rule.lastSweepAt)}. {done[rule.action]} {rule.handled} so far.</P>
					{:else if rule.action === 'delete'}
						<P>First check: {when(rule.nextSweepAt)}. Remove this rule before then to call it off.</P>
					{:else}
						<P>First check within a minute.</P>
					{/if}
					{#if rule.error && rule.state !== 'missing'}<P>{rule.error}</P>{/if}
					<div class="flex flex-wrap items-center gap-2">
						{#if rule.state !== 'missing'}
							<Button color="alternative" size="sm" type="button" onclick={() => edit(rule)}>Edit</Button>
						{/if}
						<Button color="red" size="sm" type="button" onclick={() => remove(rule.channelId)}>Remove</Button>
					</div>
				</Card>
			</li>
		{/each}
	</ul>
{/if}
