import { error } from '@sveltejs/kit';
import { developerPages } from '#lib/developer';

export function load({ params }) {
	const index = developerPages.findIndex((page) => page.slug === params.slug);
	if (index < 0) error(404, 'That page is not in the Developer Guide.');
	return { guide: developerPages[index], previous: developerPages[index - 1], next: developerPages[index + 1] };
}
