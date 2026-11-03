<script lang="ts">
	import { api } from '#lib/api.ts';
	import ReviewsView from '#lib/components/ReviewsView.svelte';
	import type { PageProps } from './$types';
	let { data }: PageProps = $props();
</script>

<ReviewsView
	username={data.username}
	initialReviews={data.reviews}
	isOwnProfile={data.isOwnProfile}
	loadPage={(page, limit) => api.profile.getReviews(data.username, page, limit)}
/>
