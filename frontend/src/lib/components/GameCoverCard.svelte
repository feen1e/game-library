<script lang="ts">
	import { resolve } from '$app/paths';

	let {
		id,
		title,
		coverUrl,
		subtitle,
		badge
	}: {
		id: number;
		title: string;
		coverUrl?: string | null;
		subtitle?: string;
		badge?: string;
	} = $props();
</script>

<a
	href={resolve('/games/[id]', { id: String(id) })}
	class="group flex flex-col overflow-hidden rounded-xl border border-black bg-white shadow-lg transition-colors hover:border-blue-500"
>
	<div class="relative aspect-3/4 overflow-hidden bg-gray-100">
		{#if coverUrl}
			<img
				src={coverUrl}
				alt={title}
				loading="lazy"
				class="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
			/>
		{:else}
			<div
				class="flex h-full w-full items-center justify-center p-4 text-center text-xs font-medium text-gray-500"
			>
				{title}
			</div>
		{/if}

		{#if badge}
			<span
				class="absolute top-2.5 right-2.5 rounded-md border border-black bg-white px-2 py-0.5 text-xs font-bold text-black"
			>
				{badge}
			</span>
		{/if}
	</div>

	<div class="border-t border-black p-3">
		<h3
			class="line-clamp-1 text-sm font-semibold text-black transition-colors group-hover:text-blue-500"
			{title}
		>
			{title}
		</h3>
		{#if subtitle}
			<div class="mt-1.5 text-xs text-gray-500">{subtitle}</div>
		{/if}
	</div>
</a>
