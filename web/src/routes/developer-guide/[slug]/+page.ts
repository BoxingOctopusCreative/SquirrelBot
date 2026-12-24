import { openGuidePage } from '#lib/guide';
import { developerGuide } from '#lib/developer';

export function load({ params }) {
	return openGuidePage(developerGuide, params.slug, 'That page is not in the Developer Guide.');
}
