<script lang="ts">
	import ProfileLibraryView from '#lib/components/ProfileLibraryView.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<svelte:head>
	<title>My Library | Game Library</title>
</svelte:head>

<ProfileLibraryView stats={data.stats} library={data.library} isOwnProfile={true} />
