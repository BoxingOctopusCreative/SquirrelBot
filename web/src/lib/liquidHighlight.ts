export type LiquidKind = 'text' | 'md' | 'string' | 'variable' | 'filter' | 'punct';

export type LiquidToken = { text: string; kind: LiquidKind };

export function highlightLiquid(source: string): LiquidToken[] {
	const tokens: LiquidToken[] = [];
	let i = 0;
	while (i < source.length) {
		if (isLineStart(source, i) && source[i] === '#') {
			let j = i;
			while (j < source.length && source[j] === '#') j++;
			if (j < source.length && source[j] === ' ') {
				push(tokens, source.slice(i, j), 'md');
				i = j;
				continue;
			}
		}
		if (source.startsWith('**', i)) {
			push(tokens, '**', 'md');
			i += 2;
			continue;
		}
		if (source[i] === '|') {
			const end = pipeFilter(source, i);
			if (end > i) {
				push(tokens, '|', 'punct');
				let name = i + 1;
				while (name < end && source[name] === ' ') name++;
				if (name > i + 1) push(tokens, source.slice(i + 1, name), 'text');
				push(tokens, source.slice(name, end), 'filter');
				i = end;
				continue;
			}
		}
		if (source.startsWith('{{', i)) {
			const end = source.indexOf('}}', i + 2);
			if (end !== -1) {
				tokenizeLiquid(tokens, source.slice(i, end + 2));
				i = end + 2;
				continue;
			}
		}
		const next = nextMark(source, i + 1);
		push(tokens, source.slice(i, next), 'text');
		i = next;
	}
	return tokens;
}

function tokenizeLiquid(tokens: LiquidToken[], tag: string) {
	push(tokens, '{{', 'punct');
	let i = 2;
	const end = tag.length - 2;
	let afterPipe = false;
	while (i < end) {
		const ch = tag[i];
		if (ch === ' ' || ch === '\t' || ch === '\n' || ch === '\r') {
			let j = i + 1;
			while (j < end && (tag[j] === ' ' || tag[j] === '\t' || tag[j] === '\n' || tag[j] === '\r')) j++;
			push(tokens, tag.slice(i, j), 'text');
			i = j;
			continue;
		}
		if (ch === '"' || ch === "'") {
			let j = i + 1;
			while (j < end && tag[j] !== ch) {
				if (tag[j] === '\\') j++;
				j++;
			}
			if (j < end) j++;
			push(tokens, tag.slice(i, j), 'string');
			i = j;
			afterPipe = false;
			continue;
		}
		if (ch === '|' || ch === ':') {
			push(tokens, ch, 'punct');
			i++;
			afterPipe = ch === '|';
			continue;
		}
		if (/[A-Za-z0-9_]/.test(ch)) {
			let j = i + 1;
			while (j < end && /[A-Za-z0-9_.]/.test(tag[j])) j++;
			push(tokens, tag.slice(i, j), afterPipe ? 'filter' : 'variable');
			i = j;
			afterPipe = false;
			continue;
		}
		push(tokens, ch, 'text');
		i++;
	}
	push(tokens, '}}', 'punct');
}

function nextMark(source: string, start: number): number {
	for (let j = start; j < source.length; j++) {
		if (source[j] === '|' || source.startsWith('**', j) || source.startsWith('{{', j)) return j;
		if (isLineStart(source, j) && source[j] === '#') return j;
	}
	return source.length;
}

function pipeFilter(source: string, index: number): number {
	let name = index + 1;
	while (name < source.length && source[name] === ' ') name++;
	if (!/[A-Za-z_]/.test(source[name] ?? '')) return index;
	let end = name + 1;
	while (end < source.length && /[A-Za-z0-9_]/.test(source[end])) end++;
	return end;
}

function isLineStart(source: string, index: number): boolean {
	return index === 0 || source[index - 1] === '\n';
}

function push(tokens: LiquidToken[], text: string, kind: LiquidKind) {
	if (text === '') return;
	const last = tokens[tokens.length - 1];
	if (last && last.kind === kind) last.text += text;
	else tokens.push({ text, kind });
}
