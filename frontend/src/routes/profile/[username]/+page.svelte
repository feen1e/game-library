<script lang="ts">
	import ProfileView from '#lib/components/ProfileView.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<ProfileView
	username={data.username}
	stats={data.stats}
	followStats={data.followStats}
	favorites={data.favorites}
	recentLibrary={data.recentLibrary}
	recentLists={data.recentLists}
	recentReviews={data.recentReviews}
	isOwnProfile={data.isOwnProfile}
/>
