<script lang="ts">
	import LibraryView from '#lib/components/LibraryView.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<LibraryView username={data.user.username} library={data.library} isOwnProfile profileHref="/me" />
