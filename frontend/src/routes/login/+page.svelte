<script lang="ts">
	import { page } from '$app/state';
	import { goto, invalidate } from '$app/navigation';
	import { api, ApiError } from '#lib/api.ts';
	import SocialAuthButtons from '#lib/components/SocialAuthButtons.svelte';
	import { resolve } from '$app/paths';

	let identifier = $state('');
	let password = $state('');
	let isSubmitting = $state(false);
	let formError = $state('');

	// Map of Go backend OAuth callback ?error=... query strings to friendly messages
	const oauthErrorMap: Record<string, string> = {
		server_error: 'A server error occurred during sign in. Please try again.',
		account_creation_failed: 'Could not create your account from the social provider.',
		provider_link_failed: 'Failed to link the social provider to your account.',
		session_failed: 'Authenticated, but failed to start a session.'
	};

	let urlError = $derived.by(() => {
		const code = page.url.searchParams.get('error');
		return code ? (oauthErrorMap[code] ?? 'An authentication error occurred.') : '';
	});

	let activeError = $derived(formError || urlError);

	async function handleSubmit(e: SubmitEvent) {
		e.preventDefault();
		formError = '';
		isSubmitting = true;

		try {
			await api.auth.login({ identifier: identifier.trim(), password });
			await invalidate('app:auth');
			await goto(resolve('/'));
		} catch (err) {
			if (err instanceof ApiError) {
				formError = err.message;
			} else {
				formError = 'Unexpected error occurred. Please try again.';
			}
		} finally {
			isSubmitting = false;
		}
	}
</script>

<svelte:head>
	<title>Log In | GameLibrary</title>
</svelte:head>

<div class="mx-auto mt-10 max-w-lg rounded-2xl border border-black bg-white p-8 shadow-xl">
	<div class="mb-8 text-center">
		<h1 class="text-2xl font-bold text-black">Welcome back</h1>
		<p class="mt-1 text-sm text-gray-500">Sign in to manage your game library and reviews</p>
	</div>

	{#if activeError}
		<div
			role="alert"
			class="mb-6 rounded-lg border border-red-800 bg-red-200 px-4 py-3 text-sm text-red-800"
		>
			{activeError}
		</div>
	{/if}

	<SocialAuthButtons label="Sign in with" />

	<div class="relative my-6">
		<div class="absolute inset-0 flex items-center">
			<div class="w-full border-t border-black"></div>
		</div>
		<div class="relative flex justify-center text-xs uppercase">
			<span class="bg-white px-3 text-gray-500">Or continue with email</span>
		</div>
	</div>

	<form onsubmit={handleSubmit} class="space-y-4">
		<div>
			<label for="identifier" class="mb-1 block text-sm font-medium text-black">
				Username or Email
			</label>
			<input
				id="identifier"
				type="text"
				required
				autocomplete="username"
				bind:value={identifier}
				placeholder="username or user@mail.com"
				class="w-full rounded-lg border-black bg-gray-100 text-sm text-black placeholder-gray-500 focus:border-blue-500 focus:bg-white focus:ring-blue-500"
			/>
		</div>

		<div>
			<label for="password" class="mb-1 block text-sm font-medium text-black"> Password </label>
			<input
				id="password"
				type="password"
				required
				autocomplete="current-password"
				bind:value={password}
				placeholder="••••••••••••••••"
				class="w-full rounded-lg border-black bg-gray-100 text-sm text-black placeholder-gray-500 focus:border-blue-500 focus:bg-white focus:ring-blue-500"
			/>
		</div>

		<button
			type="submit"
			disabled={isSubmitting}
			class="mt-2 w-full cursor-pointer rounded-lg bg-black px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-blue-500 disabled:opacity-50"
		>
			{isSubmitting ? 'Signing in...' : 'Sign in'}
		</button>
	</form>

	<p class="mt-6 text-center text-sm text-gray-500">
		Don't have an account?
		<a href={resolve('/register')} class="font-medium text-black hover:text-blue-500">Create one</a>
	</p>
</div>
