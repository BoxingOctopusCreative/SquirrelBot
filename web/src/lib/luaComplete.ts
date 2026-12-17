import { inStringOrComment, luaKeywords } from '#lib/luaHighlight';

export type CompletionKind = 'function' | 'field' | 'library' | 'keyword' | 'variable';

export type Completion = {
	label: string;
	kind: CompletionKind;
	/** Signature or type shown beside the label. */
	detail: string;
	/** One line on what it does, shown for the highlighted item. */
	doc?: string;
};

export type CompletionResult = { from: number; to: number; items: Completion[] };

const fn = (label: string, detail: string, doc: string): Completion => ({ label, kind: 'function', detail, doc });
const field = (label: string, detail: string, doc: string): Completion => ({ label, kind: 'field', detail, doc });

// The command API, in the order a script author reaches for it.
const api: Completion[] = [
	fn('reply', 'reply(text | message)', 'Sends one message to the channel. Pass a table for an embed. Returning either does the same.'),
	fn('dm', 'dm(text | message, user?)', 'DMs the author, or a mentioned member. Takes an embed table too. One DM per member, up to 5 per run.'),
	fn('liquid', 'liquid(template)', 'Fills {{ author.name }}, {{ args }}, {{ guild.name }}, and the like.'),
	fn('react', 'react(emoji)', 'Reacts to the message that ran the command.'),
	fn('delete', 'delete()', 'Deletes the message that ran the command.'),
	fn('addRole', 'addRole(role)', 'Gives the author a role selected for this command, by name or id.'),
	fn('removeRole', 'removeRole(role)', 'Takes a role selected for this command from the author.'),
	fn('remind', 'remind(wait, text | message)', 'DMs the author once after wait, such as "30m" or "2h". At least 1 minute.'),
	fn('every', 'every(wait, text | message)', 'DMs the author every wait, such as "1h", until stopped. At least 5 minutes.'),
	fn('stopTimers', 'stopTimers()', "Stops the author's timers for this command."),
	{ label: 'args', kind: 'variable', detail: 'string[]', doc: 'The words after the command name. args[1] is the first.' },
	{ label: 'argsText', kind: 'variable', detail: 'string', doc: 'Everything after the command name as one string.' },
	{ label: 'timers', kind: 'variable', detail: 'number', doc: 'How many timers the author has running for this command.' },
	{ label: 'author', kind: 'variable', detail: 'table', doc: 'The member who ran the command.' },
	{ label: 'mentions', kind: 'variable', detail: 'table[]', doc: 'Members the message mentioned, without bots.' },
	{ label: 'guild', kind: 'variable', detail: 'table', doc: 'This server.' },
	{ label: 'channelId', kind: 'variable', detail: 'string', doc: 'The channel the command ran in.' },
	{ label: 'prefix', kind: 'variable', detail: 'string', doc: "This server's command prefix." }
];

const base: Completion[] = [
	fn('assert', 'assert(v, message?)', 'Raises message when v is false or nil.'),
	fn('error', 'error(message)', 'Stops the script with an error.'),
	fn('ipairs', 'ipairs(t)', 'Loops over t[1], t[2], … in order.'),
	fn('pairs', 'pairs(t)', 'Loops over every key in t.'),
	fn('next', 'next(t, key?)', 'The key after key in t.'),
	fn('pcall', 'pcall(f, ...)', 'Calls f and catches its error.'),
	fn('xpcall', 'xpcall(f, handler)', 'Calls f and passes any error to handler.'),
	fn('select', 'select(n, ...)', 'Arguments from n on, or their count with "#".'),
	fn('tonumber', 'tonumber(v, base?)', 'v as a number, or nil.'),
	fn('tostring', 'tostring(v)', 'v as a string.'),
	fn('type', 'type(v)', 'The type of v, as a string.'),
	fn('unpack', 'unpack(t)', 'The items of t as separate values.'),
	fn('rawequal', 'rawequal(a, b)', 'Compares without metamethods.'),
	fn('rawget', 'rawget(t, k)', 'Reads t[k] without metamethods.'),
	fn('rawset', 'rawset(t, k, v)', 'Sets t[k] without metamethods.'),
	{ label: 'string', kind: 'library', detail: 'library', doc: 'Text functions: format, lower, upper, sub, find, gsub, …' },
	{ label: 'table', kind: 'library', detail: 'library', doc: 'List functions: insert, remove, concat, sort.' },
	{ label: 'math', kind: 'library', detail: 'library', doc: 'Numbers: floor, max, min, random, …' }
];

const keywordItems: Completion[] = luaKeywords.map((label) => ({ label, kind: 'keyword', detail: 'keyword' }));

const members: Record<string, Completion[]> = {
	author: [
		field('id', 'string', "The author's user id."),
		field('name', 'string', "The author's username."),
		field('displayName', 'string', "The author's nickname, or their global name."),
		field('roleIds', 'string[]', "Ids of the author's roles.")
	],
	guild: [field('id', 'string', "This server's id."), field('name', 'string', "This server's name.")],
	mention: [
		field('id', 'string', "The member's user id. Pass it to dm."),
		field('name', 'string', "The member's username."),
		field('displayName', 'string', "The member's global name, or username.")
	],
	string: [
		fn('format', 'string.format(fmt, ...)', 'Fills %s, %d, and the like in fmt.'),
		fn('lower', 'string.lower(s)', 's in lower case.'),
		fn('upper', 'string.upper(s)', 's in upper case.'),
		fn('len', 'string.len(s)', 'The length of s. #s does the same.'),
		fn('sub', 'string.sub(s, i, j?)', 'Characters i to j of s.'),
		fn('find', 'string.find(s, pattern, init?, plain?)', 'Where pattern first matches in s.'),
		fn('match', 'string.match(s, pattern)', 'The first match of pattern in s.'),
		fn('gmatch', 'string.gmatch(s, pattern)', 'Loops over every match of pattern.'),
		fn('gsub', 'string.gsub(s, pattern, repl, n?)', 'Replaces matches of pattern.'),
		fn('rep', 'string.rep(s, n)', 's repeated n times.'),
		fn('reverse', 'string.reverse(s)', 's backwards.'),
		fn('byte', 'string.byte(s, i?)', 'The byte value at i.'),
		fn('char', 'string.char(...)', 'A string from byte values.')
	],
	table: [
		fn('insert', 'table.insert(t, pos?, v)', 'Adds v to the list t.'),
		fn('remove', 'table.remove(t, pos?)', 'Removes an item from the list t.'),
		fn('concat', 'table.concat(t, sep?)', 'Joins the list t into one string.'),
		fn('sort', 'table.sort(t, less?)', 'Sorts the list t in place.'),
		fn('maxn', 'table.maxn(t)', 'The largest numeric key in t.')
	],
	math: [
		fn('floor', 'math.floor(x)', 'x rounded down.'),
		fn('ceil', 'math.ceil(x)', 'x rounded up.'),
		fn('max', 'math.max(x, ...)', 'The largest argument.'),
		fn('min', 'math.min(x, ...)', 'The smallest argument.'),
		fn('random', 'math.random(m?, n?)', 'A random number, or a whole number from m to n.'),
		fn('abs', 'math.abs(x)', 'x without its sign.'),
		fn('sqrt', 'math.sqrt(x)', 'The square root of x.'),
		fn('pow', 'math.pow(x, y)', 'x to the power y.'),
		fn('fmod', 'math.fmod(x, y)', 'The remainder of x / y.'),
		fn('modf', 'math.modf(x)', 'The whole and fractional parts of x.'),
		fn('log', 'math.log(x)', 'The natural log of x.'),
		fn('exp', 'math.exp(x)', 'e to the power x.'),
		field('pi', 'number', 'π.'),
		field('huge', 'number', 'Infinity.')
	]
};

/**
 * Lists completions for the word at caret. Without force it stays quiet until a word or
 * a member access has started, so plain typing is not interrupted.
 */
export function completeLua(source: string, caret: number, force = false): CompletionResult | null {
	if (inStringOrComment(source, caret)) return null;
	let from = caret;
	while (from > 0 && /[A-Za-z0-9_]/.test(source[from - 1])) from--;
	if (/[0-9]/.test(source[from] ?? '') && from < caret) return null;
	let to = caret;
	while (to < source.length && /[A-Za-z0-9_]/.test(source[to])) to++;
	const word = source.slice(from, caret);
	const sep = source[from - 1];

	let pool: Completion[];
	if ((sep === '.' || sep === ':') && source[from - 2] !== '.') {
		// s:upper() only makes sense on strings, so a method call offers the string library.
		const owner = sep === ':' ? 'string' : ownerBefore(source, from - 1);
		pool = owner ? (members[owner] ?? []) : [];
		if (pool.length === 0) return null;
	} else {
		if (!force && word === '') return null;
		pool = [...api, ...base, ...keywordItems, ...localNames(source, from, caret)];
	}
	const needle = word.toLowerCase();
	const items = pool.filter((item) => item.label.toLowerCase().startsWith(needle) && item.label !== word);
	// Prefix matches only; an exact match left alone means the word is already done.
	if (items.length === 0) return null;
	return { from, to, items: items.slice(0, 50) };
}

// ownerBefore names the table before a "." at dot: author, guild, a mentions[...] entry, or a library.
function ownerBefore(source: string, dot: number): string | null {
	const before = source.slice(Math.max(0, dot - 80), dot);
	if (/(?:^|[^A-Za-z0-9_.])mentions\s*\[[^\]\n]*\]$/.test(before)) return 'mention';
	const match = /(?:^|[^A-Za-z0-9_.])([A-Za-z_][A-Za-z0-9_]*)$/.exec(before);
	if (!match) return null;
	return match[1] in members && match[1] !== 'mention' ? match[1] : null;
}

// localNames offers names the script declared with local, function, or a for loop.
function localNames(source: string, from: number, to: number): Completion[] {
	const text = source.slice(0, from) + source.slice(to);
	const names = new Set<string>();
	const declare = /\b(?:local\s+function|function|local)\s+([A-Za-z_][A-Za-z0-9_]*(?:\s*,\s*[A-Za-z_][A-Za-z0-9_]*)*)/g;
	const loop = /\bfor\s+([A-Za-z_][A-Za-z0-9_]*(?:\s*,\s*[A-Za-z_][A-Za-z0-9_]*)*)\s+(?:in|=)/g;
	for (const pattern of [declare, loop]) {
		for (const match of text.matchAll(pattern)) {
			for (const name of match[1].split(',')) names.add(name.trim());
		}
	}
	const taken = new Set([...api, ...base, ...keywordItems].map((item) => item.label));
	return [...names]
		.filter((name) => !taken.has(name))
		.sort()
		.map((label) => ({ label, kind: 'variable' as const, detail: 'local' }));
}

/** What to insert for an item: functions get parentheses unless the source already has them. */
export function insertion(item: Completion, source: string, to: number): { text: string; caretOffset: number } {
	if (item.kind !== 'function' || source[to] === '(') return { text: item.label, caretOffset: item.label.length };
	const empty = item.detail.endsWith('()');
	return { text: item.label + '()', caretOffset: item.label.length + (empty ? 2 : 1) };
}
