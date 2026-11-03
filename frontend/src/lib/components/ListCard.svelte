<script lang="ts">
	import { resolve } from '$app/paths';
	import type { ListSummary } from '#lib/types.ts';

	let { list }: { list: ListSummary } = $props();

	function formatDate(iso: string) {
		return new Date(iso).toLocaleDateString(undefined, {
			year: 'numeric',
			month: 'short',
			day: 'numeric'
		});
	}
</script>

<a
	href={resolve('/lists/[list_id]', { list_id: list.id })}
	class="group flex flex-col justify-between gap-4 rounded-xl border border-black bg-white p-4 shadow-lg transition-colors hover:border-blue-500"
>
	<div>
		<h3
			class="line-clamp-1 font-semibold text-black transition-colors group-hover:text-blue-500"
			title={list.title}
		>
			{list.title}
		</h3>
		{#if list.description}
			<p class="mt-1 line-clamp-2 text-sm text-gray-500">{list.description}</p>
		{:else}
			<p class="mt-1 text-sm text-gray-500 italic">No description</p>
		{/if}
	</div>

	<div class="flex items-center justify-between text-xs text-gray-500">
		<span>{list.game_count} {list.game_count === 1 ? 'game' : 'games'}</span>
		<span>Updated {formatDate(list.updated_at)}</span>
	</div>
</a>
