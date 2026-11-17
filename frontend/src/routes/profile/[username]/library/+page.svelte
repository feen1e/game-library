<script lang="ts">
	import LibraryView from '#lib/components/LibraryView.svelte';
	import { api } from '#lib/api.ts';
	import type { PageProps } from './$types';
	let { data }: PageProps = $props();
</script>

<LibraryView
	username={data.username}
	initialPage={data.library}
	loadPage={(query) => api.profile.getLibraryByUsername(data.username, query)}
	isOwnProfile={data.isOwnProfile}
/>
