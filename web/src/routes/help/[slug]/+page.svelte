<script lang="ts">
	import GuideChapter from '#lib/GuideChapter.svelte';
	import { helpGuide } from '#lib/help';

	let { data } = $props();
</script>

<GuideChapter guide={helpGuide} page={data.current} previous={data.previous} next={data.next} />
