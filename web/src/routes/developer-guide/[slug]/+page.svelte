<script lang="ts">
	import GuideChapter from '#lib/GuideChapter.svelte';
	import { developerGuide } from '#lib/developer';

	let { data } = $props();
</script>

<GuideChapter guide={developerGuide} page={data.current} previous={data.previous} next={data.next} />
