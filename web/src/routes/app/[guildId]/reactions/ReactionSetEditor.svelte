<script lang="ts">
	import { A, Button, Card, Checkbox, Heading, P } from 'flowbite-svelte';
	import { refreshAll } from '$app/navigation';
	import { untrack } from 'svelte';
	import { sendJSON } from '#lib/api';
	import ChannelSelect from '#lib/ChannelSelect.svelte';
	import CreateChannel from '#lib/CreateChannel.svelte';
	import CreateRole from '#lib/CreateRole.svelte';
	import EmojiField from '#lib/EmojiField.svelte';
	import { storedEmojiFace } from '#lib/emoji/catalog';
	import Field from '#lib/Field.svelte';
	import IdMultiSelect from '#lib/IdMultiSelect.svelte';
	import Notice from '#lib/Notice.svelte';
	import RoleSelect from '#lib/RoleSelect.svelte';
	import TextArea from '#lib/TextArea.svelte';
	import TextInput from '#lib/TextInput.svelte';
	import type { Bundle, ReactionSet } from '#lib/types';

	let {
		bundle,
		set,
		flash = '',
		onsaved,
		onclose
	}: {
		bundle: Bundle;
		set: ReactionSet | null;
		flash?: string;
		onsaved: (id: number, message: string) => void;
		onclose: () => void;
	} = $props();

	const start = untrack(() => set);
	let channelId = $state(start?.channelId ?? '');
	let body = $state(start?.body ?? '');
	let embed = $state(start?.embed ?? false);
	let embedTitle = $state(start?.embedTitle ?? '');
	let embedColor = $state(toHex(start?.embedColor || 0x5865f2));
	let allowRoleIds = $state([...(start?.allowRoleIds ?? [])]);
	let blockRoleIds = $state([...(start?.blockRoleIds ?? [])]);
	let emoji = $state('');
	let roleId = $state('');
	let notice = $state(untrack(() => flash));
	let roleNotice = $state('');
	let busy = $state(false);

	const guildId = $derived(bundle.guild.id);
	const setsPath = $derived(`/api/guilds/${guildId}/reaction-roles/sets`);
	const roleOptions = $derived(bundle.roles.map((role) => ({ value: role.id, name: role.name })));

	function toHex(color: number): string {
		return `#${color.toString(16).padStart(6, '0')}`;
	}

	function roleName(id: string): string {
		return bundle.roles.find((role) => role.id === id)?.name ?? id;
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		notice = '';
		if (!channelId) {
			notice = 'Pick a channel for this role set.';
			return;
		}
		busy = true;
		try {
			const saved = await sendJSON<ReactionSet>(set ? `${setsPath}/${set.id}` : setsPath, set ? 'PUT' : 'POST', {
				channelId,
				body,
				embed,
				embedTitle,
				embedColor: parseInt(embedColor.slice(1), 16) || 0,
				allowRoleIds,
				blockRoleIds
			});
			await refreshAll();
			const message = set ? 'Saved. The roles message is up to date.' : 'Saved. SquirrelBot posted the roles message.';
			if (set) {
				notice = message;
			} else {
				onsaved(saved.id, message);
			}
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not save.';
		} finally {
			busy = false;
		}
	}

	async function removeSet() {
		if (!set) return;
		notice = '';
		busy = true;
		try {
			await sendJSON(`${setsPath}/${set.id}`, 'DELETE');
			await refreshAll();
			onclose();
		} catch (err) {
			notice = err instanceof Error ? err.message : 'Could not delete.';
		} finally {
			busy = false;
		}
	}

	async function addRole(event: SubmitEvent) {
		event.preventDefault();
		if (!set) return;
		roleNotice = '';
		busy = true;
		try {
			await sendJSON(`${setsPath}/${set.id}/roles`, 'POST', { emoji, roleId });
			emoji = '';
			roleNotice = 'Saved. The bot posted the reaction.';
			await refreshAll();
		} catch (err) {
			roleNotice = err instanceof Error ? err.message : 'Could not save.';
		} finally {
			busy = false;
		}
	}

	async function removeRole(id: number) {
		if (!set) return;
		roleNotice = '';
		try {
			await sendJSON(`${setsPath}/${set.id}/roles/${id}`, 'DELETE');
			await refreshAll();
		} catch (err) {
			roleNotice = err instanceof Error ? err.message : 'Could not delete.';
		}
	}
</script>

<Card size="xl" class="mb-6 flex-col gap-4 p-5">
	<Heading tag="h2" class="text-xl font-semibold">{set ? 'Edit Role Set' : 'New Role Set'}</Heading>
	<form class="grid gap-4" onsubmit={save}>
		<Field label="Channel" hint="SquirrelBot posts this role set's message here.">
			<ChannelSelect channels={bundle.channels} bind:value={channelId} emptyLabel="Choose a channel" />
		</Field>
		<CreateChannel
			{guildId}
			purpose="roles"
			after="It is selected for this role set."
			oncreated={(channel) => {
				channelId = channel.id;
			}}
		/>
		<Field
			label="Message"
			hint="SquirrelBot lists each emoji and role under this text. Leave it blank to use the default instructions."
		>
			<TextArea bind:value={body} maxlength={1500} rows={5} placeholder="Click a reaction to get the role. Remove the reaction to drop it." />
		</Field>
		<Checkbox bind:checked={embed}>Send as an embed</Checkbox>
		{#if embed}
			<Field label="Embed title">
				<TextInput bind:value={embedTitle} maxlength={256} />
			</Field>
			<Field label="Embed color">
				<input type="color" class="h-10 w-20 cursor-pointer rounded-lg border border-gray-300 dark:border-gray-600" bind:value={embedColor} />
			</Field>
		{/if}
		<Field label="Allowed roles" hint="Only members with one of these roles can pick up roles. Leave it empty to allow everyone.">
			<IdMultiSelect options={roleOptions} bind:value={allowRoleIds} />
		</Field>
		<Field label="Blocked roles" hint="Members with any of these roles can't pick up roles, even if they have an allowed role.">
			<IdMultiSelect options={roleOptions} bind:value={blockRoleIds} />
		</Field>
		<div class="flex flex-wrap items-center gap-3">
			<Button type="submit" disabled={busy}>{set ? 'Save Role Set' : 'Save and Post'}</Button>
			<Button color="alternative" type="button" disabled={busy} onclick={onclose}>Close</Button>
			{#if set}
				<Button color="red" type="button" disabled={busy} onclick={removeSet}>Delete Role Set</Button>
			{/if}
			{#if set?.messageId}
				<A href={`https://discord.com/channels/${guildId}/${set.channelId}/${set.messageId}`}>Open the roles message</A>
			{/if}
			<Notice text={notice} />
		</div>
	</form>
</Card>

{#if set}
	<Card size="xl" class="mb-6 flex-col gap-4 p-5">
		<Heading tag="h3" class="text-lg font-semibold">Reactions</Heading>
		<P class="text-sm">A message holds up to 20 reactions. Add another role set for more roles.</P>
		<form class="grid gap-4" onsubmit={addRole}>
			<Field label="Emoji" hint="Type :rofl: or :flag_ca:, or open the picker. Custom emoji from this server are in the picker too.">
				<EmojiField bind:value={emoji} emojis={bundle.emojis ?? []} serverName={bundle.guild.name} required />
			</Field>
			<Field label="Role" hint="Pick a role, or create one.">
				<RoleSelect roles={bundle.roles} bind:value={roleId} allowEmpty={false} />
			</Field>
			<div class="flex flex-wrap items-center gap-3">
				<Button type="submit" disabled={busy || set.roles.length >= 20}>Add Reaction Role</Button>
				<CreateRole
					{guildId}
					oncreated={(role) => {
						roleId = role.id;
					}}
				/>
				<Notice text={roleNotice} />
			</div>
		</form>
		<section class="grid gap-3">
			{#each set.roles as item (item.id)}
				{@const face = storedEmojiFace(item.emoji, bundle.emojis ?? [])}
				<Card size="xl" class="flex-row items-center justify-between gap-3 p-4">
					<strong class="inline-flex items-center gap-2">
						{#if face.image}<img src={face.image} alt="" class="h-6 w-6 object-contain" />{/if}
						{face.label} · {roleName(item.roleId)}
					</strong>
					<Button color="red" size="sm" type="button" onclick={() => removeRole(item.id)}>Delete</Button>
				</Card>
			{:else}
				<P class="text-sm">No reactions in this role set yet.</P>
			{/each}
		</section>
	</Card>
{/if}
