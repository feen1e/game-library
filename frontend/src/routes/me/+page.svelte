<script lang="ts">
	import { resolve } from '$app/paths';
	import ProfileView from '#lib/components/ProfileView.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<ProfileView
	username={data.user.username}
	stats={data.user}
	followStats={data.followStats}
	recentLibrary={data.recentLibrary}
	recentReviews={data.recentReviews}
	isOwnProfile
	libraryHref={resolve('/me/library')}
/>
