<script lang="ts">
	import ProfileView from '#lib/components/ProfileView.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<ProfileView
	username={data.user.username}
	stats={data.user}
	followStats={data.followStats}
	recentLibrary={data.recentLibrary}
	recentLists={data.recentLists}
	recentReviews={data.recentReviews}
	isOwnProfile
	libraryHref="/me/library"
	listsHref="/me/lists"
/>
