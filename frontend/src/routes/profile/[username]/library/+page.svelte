<script lang="ts">
	import ProfileLibraryView from '#lib/components/ProfileLibraryView.svelte'; // wherever yours lives
	import type { PageProps } from './$types';
	let { data }: PageProps = $props();
</script>

<ProfileLibraryView
	username={data.username}
	library={data.library}
	isOwnProfile={data.isOwnProfile}
/>
