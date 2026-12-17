<script lang="ts">
	import { Button, Card, Checkbox, Heading, Helper, Input, Label, P } from 'flowbite-svelte';
	import { refreshAll } from '$app/navigation';
	import { untrack } from 'svelte';
	import { sendJSON, when } from '#lib/api';
	import ChannelSelect from '#lib/ChannelSelect.svelte';
	import CreateChannel from '#lib/CreateChannel.svelte';
	import Field from '#lib/Field.svelte';
	import Notice from '#lib/Notice.svelte';
	import NumberInput from '#lib/NumberInput.svelte';
	import PageIntro from '#lib/PageIntro.svelte';
	import RoleSelect from '#lib/RoleSelect.svelte';
	import TextArea from '#lib/TextArea.svelte';
	import TextInput from '#lib/TextInput.svelte';
	import type { Bundle, GateApplication, GateMember } from '#lib/types';

	let { data }: { data: { bundle: Bundle; pending: GateMember[]; recent: GateMember[] } } = $props();
	let gate = $state(
		untrack(() => ({
			...data.bundle.gate,
			exemptRoleIds: [...(data.bundle.gate.exemptRoleIds ?? [])],
			assignRoleIds: [...(data.bundle.gate.assignRoleIds ?? [])],
			unassignRoleIds: [...(data.bundle.gate.unassignRoleIds ?? [])]
		}))
	);
	let questions = $state(untrack(() => [...(data.bundle.gate.questions ?? [])]));
	let deadlineHours = $state(untrack(() => Math.max(1, Math.round(data.bundle.gate.deadlineSeconds / 3600))));
	let warnHours = $state(untrack(() => Math.round(data.bundle.gate.warnBeforeSeconds / 3600)));
	let panelChannel = $state(untrack(() => data.bundle.channels[0]?.id ?? ''));
	let notice = $state('');
	let busy = $state(false);
	let openId = $state('');
	let application = $state<GateApplication | null>(null);
	let reviewNotice = $state('');
	let reviewing = $state(false);
	let confirmReject = $state(false);
	let decided = $state('');

	async function toggleApplication(member: GateMember) {
		if (openId === member.userId) {
			openId = '';
			return;
		}
		openId = member.userId;
		application = null;
		decided = '';
		reviewNotice = '';
		confirmReject = false;
		try {
			const loaded = await sendJSON<GateApplication>(
				`/api/guilds/${data.bundle.guild.id}/gate/members/${member.userId}`,
				'GET'
			);
			if (openId === member.userId) application = loaded;
		} catch (err) {
			reviewNotice = err instanceof Error ? err.message : 'Could not load the application.';
		}
	}

	async function review(userId: string, action: 'approve' | 'reject') {
		reviewing = true;
		reviewNotice = '';
		try {
			const result = await sendJSON<{ message: string }>(
				`/api/guilds/${data.bundle.guild.id}/gate/members/${userId}/review`,
				'POST',
				{ action }
			);
			openId = '';
			decided = `${application?.userName || userId}: ${result.message}`;
			await refreshAll();
		} catch (err) {
			reviewNotice = err instanceof Error ? err.message : 'Could not review the application.';
			confirmReject = false;
		} finally {
			reviewing = false;
		}
	}

	function addQuestion() {
		if (questions.length >= 4) return;
		questions.push('');
	}

	function removeQuestion(index: number) {
		questions.splice(index, 1);
	}

	function statusLabel(status: string) {
		if (status === 'review') return 'Waiting for review';
		if (status === 'pending') return 'Has not finished';
		if (status === 'kick_failed') return 'Removal failed';
		return status;
	}

	function toggleListed(ids: string[], id: string) {
		return ids.includes(id) ? ids.filter((role) => role !== id) : [...ids, id];
	}

	function toggleExempt(id: string) {
		gate.exemptRoleIds = toggleListed(gate.exemptRoleIds, id);
	}

	async function save() {
		busy = true;
		notice = '';
		try {
			await sendJSON(`/api/guilds/${data.bundle.guild.id}/gate`, 'PUT', {
				...gate,
				questions,
				deadlineSeconds: deadlineHours * 3600,
				warnBeforeSeconds: warnHours * 3600
			});
			notice = 'Saved. Application updated.';
			await refreshAll();
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not save.';
		} finally {
			busy = false;
		}
	}

	async function postPanel() {
		notice = '';
		try {
			await sendJSON(`/api/guilds/${data.bundle.guild.id}/gate/panel`, 'POST', { channelId: panelChannel });
			notice = 'Message posted.';
			await refreshAll();
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not post.';
		}
	}
</script>

<svelte:head><title>Server Application · SquirrelBot</title></svelte:head>
<PageIntro kicker="Application" title="Server Application">
	<P>New members get a deadline to answer the questions. The first question is always "What is your age?". An answer below the minimum age removes them immediately, unless they already have an exempt role. Finishing the form sends the answers to the review channel. A moderator approves or rejects them there, or here by opening the application under Waiting. Approval clears the deadline and can add one role and remove another. Rejection removes them.</P>
</PageIntro>

<Card size="xl" class="mb-6 flex-col p-5">
	<form class="grid gap-4" onsubmit={(event) => { event.preventDefault(); save(); }}>
		<Checkbox bind:checked={gate.active}>Server application on</Checkbox>
		{#if !gate.active}<P>Turn this on before members can answer the questions.</P>{/if}
		<Checkbox bind:checked={gate.enabled}>Kick people who miss the deadline</Checkbox>
		<fieldset class="grid gap-3">
			<legend class="text-sm font-medium">Questions</legend>
			<Helper>Age is always first and cannot be changed. Add up to 4 more. Each one can be 45 characters, which is Discord's limit for a form label.</Helper>
			<div class="flex flex-wrap items-center gap-2">
				<Label for="age-question" class="w-32">Age question</Label>
				<Input id="age-question" class="min-w-48 flex-1" value="What is your age?" disabled />
			</div>
			{#each questions as _, index (index)}
				<div class="flex flex-wrap items-center gap-2">
					<Label for="question-{index}" class="w-32">Question {index + 2}</Label>
					<TextInput id="question-{index}" class="min-w-48 flex-1" bind:value={questions[index]} maxlength={45} placeholder="Question" required />
					<Button color="alternative" type="button" onclick={() => removeQuestion(index)}>Remove</Button>
				</div>
			{/each}
			{#if questions.length < 4}
				<Button color="alternative" type="button" onclick={addQuestion}>Add Question</Button>
			{/if}
		</fieldset>
		<Field label="Minimum age" hint="13 to 120. An answer below this removes them. Post the message again after you change it.">
			<NumberInput min={13} max={120} required bind:value={gate.minAge} />
		</Field>
		<div class="grid gap-4 md:grid-cols-2">
			<Field label="Hours to comply"><NumberInput min={1} max={720} bind:value={deadlineHours} /></Field>
			<Field label="Warn this many hours before" hint="0 skips the warning."><NumberInput min={0} max={719} bind:value={warnHours} /></Field>
		</div>
		<Field label="Kick reason"><TextInput bind:value={gate.kickReason} maxlength={400} required /></Field>
		<Field label="Direct message on join" hint="Placeholders: {'{server} {duration}'}">
			<TextArea bind:value={gate.dmMessage} rows={6} />
		</Field>
		<Field label="Review channel" hint="Moderators approve or reject applications here. If this is empty, the log channel is used. A channel you create here is hidden from members.">
			<ChannelSelect channels={data.bundle.channels} bind:value={gate.reviewChannelId} />
		</Field>
		<CreateChannel
			guildId={data.bundle.guild.id}
			purpose="application-review"
			after="Save the application to use it."
			oncreated={(channel) => { gate.reviewChannelId = channel.id; }}
		/>
		<Field label="Log channel" hint="Kicks are recorded here."><ChannelSelect channels={data.bundle.channels} bind:value={gate.logChannelId} /></Field>
		<div class="grid gap-4 md:grid-cols-2">
			<Field label="Role to add" hint="Approval gives the member this role.">
				<RoleSelect roles={data.bundle.roles} bind:value={() => gate.assignRoleIds[0] ?? '', (id) => (gate.assignRoleIds = id ? [id] : [])} />
			</Field>
			<Field label="Role to remove" hint="Approval takes this role away. Pick a different role than the one you add.">
				<RoleSelect roles={data.bundle.roles} bind:value={() => gate.unassignRoleIds[0] ?? '', (id) => (gate.unassignRoleIds = id ? [id] : [])} />
			</Field>
		</div>
		<fieldset class="grid gap-2">
			<legend class="text-sm font-medium">Exempt roles</legend>
			<Helper>Members who already have one of these roles are not removed. That includes people who were in the server before you turned this on.</Helper>
			{#each data.bundle.roles as role (role.id)}
				<Checkbox checked={gate.exemptRoleIds.includes(role.id)} onchange={() => toggleExempt(role.id)}>{role.name}</Checkbox>
			{/each}
		</fieldset>
		<div class="flex flex-wrap items-center gap-3">
			<Button type="submit" disabled={busy}>Save Application</Button>
			<Notice text={notice} />
		</div>
	</form>
</Card>

<Card size="xl" class="mb-6 flex-col gap-4 p-5">
	<Heading tag="h2" class="font-display text-xl font-semibold">Application message</Heading>
	<P class="text-sm">Save first. Members press Answer questions and fill out the form. Posting in the same channel updates the current message.</P>
	<Field label="Channel"><ChannelSelect channels={data.bundle.channels} bind:value={panelChannel} allowEmpty={false} /></Field>
	<Button type="button" onclick={postPanel}>Post Message</Button>
</Card>

<section class="grid gap-6">
	<div>
		<Heading tag="h2" class="mb-3 font-display text-xl font-semibold">Waiting</Heading>
		<P class="mb-3 text-sm">Open an application waiting for review to read the answers and approve or reject it.</P>
		{#if decided}<div class="mb-3"><Notice text={decided} ok /></div>{/if}
		<div class="list grid gap-3">
			{#each data.pending as member (member.userId)}
				<Card size="xl" class="flex-col gap-1 p-4">
					{#if member.status === 'review'}
						<button
							type="button"
							class="flex w-full items-baseline justify-between gap-3 text-left"
							aria-expanded={openId === member.userId}
							aria-controls="application-{member.userId}"
							onclick={() => toggleApplication(member)}
						>
							<strong>{member.userName || member.userId}</strong>
							<span class="font-mono text-sm text-primary-700 dark:text-primary-400">{statusLabel(member.status)} · {openId === member.userId ? 'Hide' : 'Review'}</span>
						</button>
					{:else}
						<header class="flex items-baseline justify-between gap-3">
							<strong>{member.userName || member.userId}</strong>
							<span class="font-mono text-sm text-gray-500">{statusLabel(member.status)}</span>
						</header>
					{/if}
					<P class="font-mono text-sm">Joined {when(member.joinedAt)} · deadline {when(member.deadlineAt)}</P>
					{#if openId === member.userId}
						<div id="application-{member.userId}" class="mt-3 grid gap-3 border-t border-gray-200 pt-3 dark:border-gray-700">
							{#if application && application.userId === member.userId}
								{#if application.postFound && application.answers?.length}
									<dl class="grid gap-2">
										{#each application.answers as item, index (index)}
											<div>
												<dt class="text-sm font-medium">{item.question}</dt>
												<dd class="text-sm whitespace-pre-wrap">{item.answer}</dd>
											</div>
										{/each}
									</dl>
								{:else}
									<P class="text-sm">The review post is gone, or it came in before the dashboard could find it, so the answers cannot be shown here. Approve and Reject still work.</P>
								{/if}
								<div class="flex flex-wrap items-center gap-3">
									<Button color="green" type="button" disabled={reviewing} onclick={() => review(member.userId, 'approve')}>Approve</Button>
									{#if confirmReject}
										<Button color="red" type="button" disabled={reviewing} onclick={() => review(member.userId, 'reject')}>Reject and Remove</Button>
										<Button color="alternative" type="button" disabled={reviewing} onclick={() => (confirmReject = false)}>Cancel</Button>
									{:else}
										<Button color="red" type="button" disabled={reviewing} onclick={() => (confirmReject = true)}>Reject</Button>
									{/if}
									<Notice text={reviewNotice} />
								</div>
								{#if confirmReject}<Helper>Rejecting removes them from the server.</Helper>{/if}
							{:else if reviewNotice}
								<Notice text={reviewNotice} />
							{:else}
								<P class="text-sm">Loading the application…</P>
							{/if}
						</div>
					{/if}
				</Card>
			{:else}
				<P class="text-sm">Nobody is waiting.</P>
			{/each}
		</div>
	</div>
	<div>
		<Heading tag="h2" class="mb-3 font-display text-xl font-semibold">Removed this week</Heading>
		<div class="list grid gap-3">
			{#each data.recent as member (member.userId)}
				<Card size="xl" class="p-4">{member.userName || member.userId} · {when(member.deadlineAt)}</Card>
			{:else}
				<P class="text-sm">No recent kicks.</P>
			{/each}
		</div>
	</div>
</section>
