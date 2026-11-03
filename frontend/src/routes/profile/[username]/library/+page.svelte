<script lang="ts">
	import LibraryView from '#lib/components/LibraryView.svelte'; // wherever yours lives
	import type { PageProps } from './$types';
	let { data }: PageProps = $props();
</script>

<LibraryView username={data.username} library={data.library} isOwnProfile={data.isOwnProfile} />
