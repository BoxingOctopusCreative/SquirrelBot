export type SelectionRange = {
	start: number;
	end: number;
};

export function readSelection(
	el: HTMLInputElement | HTMLTextAreaElement | undefined,
	value: string
): SelectionRange {
	const start = el?.selectionStart ?? value.length;
	const end = el?.selectionEnd ?? start;
	return { start, end };
}

export function insertAt(
	value: string,
	insertion: string,
	range: SelectionRange,
	maxlength?: number
): { value: string; cursor: number } {
	const before = value.slice(0, range.start);
	const after = value.slice(range.end);
	if (typeof maxlength === 'number' && maxlength >= 0) {
		const room = maxlength - (before.length + after.length);
		if (room <= 0) return { value, cursor: range.end };
		if (insertion.length > room) return { value, cursor: range.end };
	}
	return {
		value: before + insertion + after,
		cursor: before.length + insertion.length
	};
}
