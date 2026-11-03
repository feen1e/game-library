<script lang="ts">
	import { api } from '#lib/api.ts';
	import ReviewsView from '#lib/components/ReviewsView.svelte';
	import type { PageProps } from './$types';
	let { data }: PageProps = $props();
</script>

<ReviewsView
	username={data.user.username}
	initialReviews={data.reviews}
	isOwnProfile
	loadPage={(page, limit) => api.profile.getMyReviews(page, limit)}
	profileHref="/me"
/>
