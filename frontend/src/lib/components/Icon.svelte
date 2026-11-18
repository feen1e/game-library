<script lang="ts">
	// Small inline icons
	export type IconName = 'arrow-left' | 'arrow-right' | 'chevron-left' | 'chevron-right';

	let { name, class: className = 'size-4' }: { name: IconName; class?: string } = $props();

	const paths: Record<IconName, string> = {
		'arrow-left': 'M19 12H5m0 0 6-6m-6 6 6 6',
		'arrow-right': 'M5 12h14m0 0-6-6m6 6-6 6',
		'chevron-left': 'm15 18-6-6 6-6',
		'chevron-right': 'm9 18 6-6-6-6'
	};
</script>

<svg
	xmlns="http://www.w3.org/2000/svg"
	viewBox="0 0 24 24"
	fill="none"
	stroke="currentColor"
	stroke-width="2"
	stroke-linecap="round"
	stroke-linejoin="round"
	aria-hidden="true"
	class="shrink-0 {className}"
>
	<path d={paths[name]} />
</svg>
