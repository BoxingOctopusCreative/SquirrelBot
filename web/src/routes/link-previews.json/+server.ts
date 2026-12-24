import { json } from '@sveltejs/kit';
import { linkPreviews } from '#lib/linkPreviews';

/** Written to the build as a file. The Go server reads it to put preview tags in each page. */
export const prerender = true;

export function GET() {
	return json(linkPreviews);
}
