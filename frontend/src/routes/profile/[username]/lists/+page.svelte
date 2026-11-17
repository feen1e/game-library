<script lang="ts">
	import ListsView from '#lib/components/ListsView.svelte';
	import type { PageProps } from './$types';
	let { data }: PageProps = $props();
</script>

<ListsView username={data.username} lists={data.lists} isOwnProfile={data.isOwnProfile} />
