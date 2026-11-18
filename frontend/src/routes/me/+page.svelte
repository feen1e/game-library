<script lang="ts">
	import ProfileView from '#lib/components/ProfileView.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<ProfileView
	username={data.user.username}
	stats={data.user}
	followStats={data.followStats}
	favorites={data.favorites}
	recentLibrary={data.recentLibrary}
	recentLists={data.recentLists}
	recentReviews={data.recentReviews}
	isOwnProfile
	followersHref="/me/followers"
	followingHref="/me/following"
	libraryHref="/me/library"
	listsHref="/me/lists"
	reviewsHref="/me/reviews"
/>
