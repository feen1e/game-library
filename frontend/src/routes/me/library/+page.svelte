<script lang="ts">
	import { resolve } from '$app/paths';
	import ProfileLibraryView from '#lib/components/ProfileLibraryView.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<ProfileLibraryView
	username={data.user.username}
	library={data.library}
	isOwnProfile
	profileHref={resolve('/me')}
/>
