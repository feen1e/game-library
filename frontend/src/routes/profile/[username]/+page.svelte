<script lang="ts">
	import ProfileLibraryView from '#lib/components/ProfileLibraryView.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<svelte:head>
	<title>{data.stats.username}'s Profile | GameLibrary</title>
</svelte:head>

<ProfileLibraryView stats={data.stats} library={data.library} isOwnProfile={data.isOwnProfile} />
