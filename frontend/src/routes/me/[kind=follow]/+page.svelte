<script lang="ts">
	import { api } from '#lib/api.ts';
	import FollowListView from '#lib/components/FollowListView.svelte';
	import type { PageProps } from './$types';
	let { data }: PageProps = $props();
</script>

<FollowListView
	username={data.username}
	kind={data.kind}
	users={data.users}
	followStats={data.followStats}
	isOwnProfile={data.isOwnProfile}
	profileHref="/me"
	followersHref="/me/followers"
	followingHref="/me/following"
	loadPage={(page, limit) =>
		data.kind === 'followers'
			? api.profile.getMyFollowers(page, limit)
			: api.profile.getMyFollowing(page, limit)}
/>
