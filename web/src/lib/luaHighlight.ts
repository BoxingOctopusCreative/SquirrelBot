export type LuaKind = 'text' | 'comment' | 'string' | 'liquid' | 'number' | 'keyword' | 'builtin' | 'punct';

export type LuaToken = { text: string; kind: LuaKind };

export const luaKeywords = [
	'and', 'break', 'do', 'else', 'elseif', 'end', 'false', 'for', 'function', 'if', 'in',
	'local', 'nil', 'not', 'or', 'repeat', 'return', 'then', 'true', 'until', 'while'
];

// Names a command script can reach: the bot's API and the safe parts of the standard library.
export const luaBuiltins = [
	'reply', 'dm', 'liquid', 'react', 'delete', 'addRole', 'removeRole',
	'remind', 'every', 'stopTimers',
	'args', 'argsText', 'author', 'guild', 'mentions', 'channelId', 'prefix', 'timers',
	'assert', 'error', 'ipairs', 'next', 'pairs', 'pcall', 'rawequal', 'rawget', 'rawset',
	'select', 'tonumber', 'tostring', 'type', 'unpack', 'xpcall', 'string', 'table', 'math'
];

const keywords = new Set(luaKeywords);
const builtins = new Set(luaBuiltins);

type Lexeme = { text: string; kind: LuaKind; open?: boolean };

export function highlightLua(source: string): LuaToken[] {
	const tokens: LuaToken[] = [];
	for (const lexeme of lex(source)) {
		if (lexeme.kind === 'string') pushString(tokens, lexeme.text);
		else push(tokens, lexeme.text, lexeme.kind);
	}
	return tokens;
}

/** True when index sits inside a string or comment, where completion should stay quiet. */
export function inStringOrComment(source: string, index: number): boolean {
	const lexemes = lex(source.slice(0, index));
	const last = lexemes[lexemes.length - 1];
	return !!last && (last.kind === 'string' || last.kind === 'comment') && !!last.open;
}

function lex(source: string): Lexeme[] {
	const out: Lexeme[] = [];
	let i = 0;
	while (i < source.length) {
		const ch = source[i];
		if (source.startsWith('--', i)) {
			const level = longBracket(source, i + 2);
			const end = level >= 0 ? closeLongBracket(source, i + 2, level) : lineEnd(source, i);
			const open = end < 0 || (level < 0 && end === source.length);
			const stop = end < 0 ? source.length : end;
			out.push({ text: source.slice(i, stop), kind: 'comment', open });
			i = stop;
			continue;
		}
		if (ch === '"' || ch === "'") {
			const end = endQuoted(source, i);
			out.push({ text: source.slice(i, end.index), kind: 'string', open: !end.closed });
			i = end.index;
			continue;
		}
		if (ch === '[') {
			const level = longBracket(source, i);
			if (level >= 0) {
				const end = closeLongBracket(source, i, level);
				const stop = end < 0 ? source.length : end;
				out.push({ text: source.slice(i, stop), kind: 'string', open: end < 0 });
				i = stop;
				continue;
			}
		}
		if (/[0-9]/.test(ch) || (ch === '.' && /[0-9]/.test(source[i + 1] ?? ''))) {
			const match = /^(0[xX][0-9a-fA-F]+|[0-9]*\.?[0-9]+(?:[eE][+-]?[0-9]+)?)/.exec(source.slice(i, i + 64));
			const length = match ? match[0].length : 1;
			out.push({ text: source.slice(i, i + length), kind: 'number' });
			i += length;
			continue;
		}
		if (/[A-Za-z_]/.test(ch)) {
			let j = i + 1;
			while (j < source.length && /[A-Za-z0-9_]/.test(source[j])) j++;
			const word = source.slice(i, j);
			// author.name is a field, not the global name.
			const afterDot = source[i - 1] === '.' && source[i - 2] !== '.';
			const kind = keywords.has(word) ? 'keyword' : builtins.has(word) && !afterDot ? 'builtin' : 'text';
			out.push({ text: word, kind });
			i = j;
			continue;
		}
		if (/\s/.test(ch)) {
			let j = i + 1;
			while (j < source.length && /\s/.test(source[j])) j++;
			out.push({ text: source.slice(i, j), kind: 'text' });
			i = j;
			continue;
		}
		out.push({ text: ch, kind: 'punct' });
		i++;
	}
	return out;
}

// longBracket returns the level of a [[ or [=[ opener at index, or -1.
function longBracket(source: string, index: number): number {
	if (source[index] !== '[') return -1;
	let j = index + 1;
	while (source[j] === '=') j++;
	return source[j] === '[' ? j - index - 1 : -1;
}

// closeLongBracket returns the index after the matching closer, or -1 while it is still open.
function closeLongBracket(source: string, index: number, level: number): number {
	const closer = ']' + '='.repeat(level) + ']';
	const end = source.indexOf(closer, index + level + 2);
	return end === -1 ? -1 : end + closer.length;
}

function lineEnd(source: string, index: number): number {
	const end = source.indexOf('\n', index);
	return end === -1 ? source.length : end;
}

function endQuoted(source: string, start: number): { index: number; closed: boolean } {
	const quote = source[start];
	let i = start + 1;
	while (i < source.length) {
		if (source[i] === '\\') {
			i += 2;
			continue;
		}
		if (source[i] === quote) return { index: i + 1, closed: true };
		if (source[i] === '\n') return { index: i, closed: false };
		i++;
	}
	return { index: source.length, closed: false };
}

// pushString marks {{ ... }} and {% ... %} inside a string, since liquid() fills those in.
function pushString(tokens: LuaToken[], text: string) {
	let i = 0;
	while (i < text.length) {
		const open = i + text.slice(i).search(/\{[{%]/);
		const close = open < i ? -1 : text.indexOf(text[open + 1] === '%' ? '%}' : '}}', open + 2);
		if (close === -1) {
			push(tokens, text.slice(i), 'string');
			return;
		}
		push(tokens, text.slice(i, open), 'string');
		push(tokens, text.slice(open, close + 2), 'liquid');
		i = close + 2;
	}
}

function push(tokens: LuaToken[], text: string, kind: LuaKind) {
	if (text === '') return;
	const last = tokens[tokens.length - 1];
	if (last && last.kind === kind) last.text += text;
	else tokens.push({ text, kind });
}
