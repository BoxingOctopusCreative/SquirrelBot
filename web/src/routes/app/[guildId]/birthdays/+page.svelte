<script lang="ts">
	import {
		Button,
		Card,
		Checkbox,
		P,
		Table,
		TableBody,
		TableBodyCell,
		TableBodyRow,
		TableHead,
		TableHeadCell
	} from 'flowbite-svelte';
	import { untrack } from 'svelte';
	import { sendJSON } from '#lib/api';
	import ChannelSelect from '#lib/ChannelSelect.svelte';
	import ChoiceSelect from '#lib/ChoiceSelect.svelte';
	import Field from '#lib/Field.svelte';
	import Notice from '#lib/Notice.svelte';
	import PageIntro from '#lib/PageIntro.svelte';
	import TextArea from '#lib/TextArea.svelte';
	import type { BirthdayConfig, BirthdayEntry, Bundle } from '#lib/types';

	let {
		data
	}: {
		data: { bundle: Bundle; config: BirthdayConfig; entries: BirthdayEntry[] };
	} = $props();

	let cfg = $state<BirthdayConfig>(untrack(() => ({ ...data.config })));
	let entries = $state<BirthdayEntry[]>(untrack(() => [...data.entries]));
	let notice = $state('');
	let listNotice = $state('');
	let busy = $state(false);
	let resetting = $state(false);
	let confirmReset = $state(false);
	let deletingId = $state('');

	const months = [
		'',
		'January',
		'February',
		'March',
		'April',
		'May',
		'June',
		'July',
		'August',
		'September',
		'October',
		'November',
		'December'
	];

	const timezones = [
		{ value: 'UTC', name: 'UTC' },
		{ value: 'America/New_York', name: 'America/New_York (Eastern)' },
		{ value: 'America/Chicago', name: 'America/Chicago (Central)' },
		{ value: 'America/Denver', name: 'America/Denver (Mountain)' },
		{ value: 'America/Los_Angeles', name: 'America/Los_Angeles (Pacific)' },
		{ value: 'America/Anchorage', name: 'America/Anchorage (Alaska)' },
		{ value: 'Pacific/Honolulu', name: 'Pacific/Honolulu (Hawaii)' },
		{ value: 'America/Toronto', name: 'America/Toronto' },
		{ value: 'America/Vancouver', name: 'America/Vancouver' },
		{ value: 'America/Sao_Paulo', name: 'America/Sao_Paulo' },
		{ value: 'Europe/London', name: 'Europe/London' },
		{ value: 'Europe/Paris', name: 'Europe/Paris' },
		{ value: 'Europe/Berlin', name: 'Europe/Berlin' },
		{ value: 'Asia/Tokyo', name: 'Asia/Tokyo' },
		{ value: 'Asia/Seoul', name: 'Asia/Seoul' },
		{ value: 'Asia/Singapore', name: 'Asia/Singapore' },
		{ value: 'Asia/Kolkata', name: 'Asia/Kolkata' },
		{ value: 'Australia/Sydney', name: 'Australia/Sydney' },
		{ value: 'Pacific/Auckland', name: 'Pacific/Auckland' }
	];

	function formatDate(entry: BirthdayEntry): string {
		const month = months[entry.month] || String(entry.month);
		if (entry.birthYear && entry.birthYear > 0) {
			return `${month} ${entry.day}, ${entry.birthYear}`;
		}
		return `${month} ${entry.day}`;
	}

	async function save() {
		busy = true;
		notice = '';
		try {
			const saved = await sendJSON<BirthdayConfig>(
				`/api/guilds/${data.bundle.guild.id}/birthdays`,
				'PUT',
				$state.snapshot(cfg)
			);
			cfg = { ...saved };
			notice = 'Saved. Birthday settings updated.';
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not save.';
		} finally {
			busy = false;
		}
	}

	async function removeEntry(userId: string) {
		deletingId = userId;
		listNotice = '';
		try {
			await sendJSON<void>(`/api/guilds/${data.bundle.guild.id}/birthdays/${userId}`, 'DELETE');
			entries = entries.filter((entry) => entry.userId !== userId);
			listNotice = 'Removed birthday entry.';
		} catch (err) {
			listNotice = err instanceof Error ? err.message : 'Could not delete that birthday.';
		} finally {
			deletingId = '';
		}
	}

	async function resetAll() {
		resetting = true;
		listNotice = '';
		try {
			const res = await sendJSON<{ deleted: number }>(
				`/api/guilds/${data.bundle.guild.id}/birthdays/reset`,
				'POST'
			);
			entries = [];
			confirmReset = false;
			listNotice =
				res.deleted === 1
					? 'Cleared 1 birthday entry.'
					: `Cleared ${res.deleted} birthday entries.`;
		} catch (err) {
			listNotice = err instanceof Error ? err.message : 'Could not clear birthday entries.';
		} finally {
			resetting = false;
		}
	}
</script>

<svelte:head><title>Birthdays · SquirrelBot</title></svelte:head>
<PageIntro kicker="Community" title="Birthdays">
	<P>
		Members can register, edit, view, or delete their birthday with <code>/birthday</code>. When a
		member's birthday arrives in the server timezone, SquirrelBot posts a notification in the
		channel you choose.
	</P>
</PageIntro>

<div class="grid gap-6">
	<Card size="xl" class="flex-col p-5">
		<form
			class="grid gap-4"
			onsubmit={(event) => {
				event.preventDefault();
				save();
			}}
		>
			<Checkbox bind:checked={cfg.enabled}>Birthday notifications on</Checkbox>
			{#if !cfg.enabled}
				<P>Turn this on to let members register birthdays and receive birthday alerts.</P>
			{/if}

			<Field
				label="Notification channel"
				hint="Where SquirrelBot posts birthday notifications."
			>
				<ChannelSelect channels={data.bundle.channels} bind:value={cfg.channelId} />
			</Field>

			<Field
				label="Server timezone"
				hint="Birthdays trigger when the date turns over in this timezone."
			>
				<ChoiceSelect options={timezones} bind:value={cfg.timezone} />
			</Field>

			<Field
				label="Message template"
				hint={'Optional. Use {user}, {username}, and {age}. Leave blank for the default message.'}
			>
				<TextArea
					rows={3}
					maxlength={1000}
					placeholder="Happy birthday, {'{user}'}!"
					bind:value={cfg.message}
				/>
			</Field>

			<div class="flex flex-wrap items-center gap-3">
				<Button type="submit" disabled={busy}>Save Birthdays</Button>
				<Notice text={notice} />
			</div>
		</form>
	</Card>

	<Card size="xl" class="flex-col gap-4 p-5">
		<div class="flex flex-wrap items-center justify-between gap-3">
			<div>
				<h2 class="text-lg font-semibold text-gray-900 dark:text-white">
					Registered Birthdays ({entries.length})
				</h2>
				<P class="text-sm">Members who have saved a birthday in this server.</P>
			</div>

			<div class="flex flex-wrap items-center gap-2">
				{#if confirmReset}
					<Button color="red" size="sm" disabled={resetting} onclick={resetAll}>
						Confirm Reset
					</Button>
					<Button
						color="alternative"
						size="sm"
						disabled={resetting}
						onclick={() => {
							confirmReset = false;
						}}
					>
						Cancel
					</Button>
				{:else}
					<Button
						color="red"
						outline
						size="sm"
						disabled={resetting || entries.length === 0}
						onclick={() => {
							confirmReset = true;
						}}
					>
						Reset All Birthdays
					</Button>
				{/if}
			</div>
		</div>

		<Notice text={listNotice} />

		{#if entries.length === 0}
			<P>No birthdays registered yet.</P>
		{:else}
			<Table hoverable>
				<TableHead>
					<TableHeadCell>Member</TableHeadCell>
					<TableHeadCell>Birthday</TableHeadCell>
					<TableHeadCell class="text-right">Action</TableHeadCell>
				</TableHead>
				<TableBody>
					{#each entries as entry (entry.userId)}
						<TableBodyRow>
							<TableBodyCell>
								<div class="font-medium text-gray-900 dark:text-white">
									{entry.userName || entry.userId}
								</div>
								<div class="text-xs text-gray-500 dark:text-gray-400">{entry.userId}</div>
							</TableBodyCell>
							<TableBodyCell>{formatDate(entry)}</TableBodyCell>
							<TableBodyCell class="text-right">
								<Button
									color="red"
									outline
									size="xs"
									disabled={deletingId === entry.userId}
									onclick={() => removeEntry(entry.userId)}
								>
									Delete
								</Button>
							</TableBodyCell>
						</TableBodyRow>
					{/each}
				</TableBody>
			</Table>
		{/if}
	</Card>
</div>
