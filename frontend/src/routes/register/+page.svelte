<script lang="ts">
	import { goto, invalidate } from '$app/navigation';
	import { api, ApiError } from '#lib/api.ts';
	import SocialAuthButtons from '#lib/components/SocialAuthButtons.svelte';
	import { resolve } from '$app/paths';

	let username = $state('');
	let email = $state('');
	let password = $state('');
	let confirmPassword = $state('');
	let isSubmitting = $state(false);
	let errorMessage = $state('');

	async function handleSubmit(e: SubmitEvent) {
		e.preventDefault();
		errorMessage = '';

		if (password.length < 16) {
			errorMessage = 'Password must be at least 16 characters long.';
			return;
		}

		if (password !== confirmPassword) {
			errorMessage = 'Passwords do not match.';
			return;
		}

		isSubmitting = true;

		try {
			await api.auth.register({
				username: username.trim(),
				email: email.trim(),
				password
			});
			await invalidate('app:auth');
			await goto(resolve('/'));
		} catch (err) {
			if (err instanceof ApiError) {
				errorMessage = err.message;
			} else {
				errorMessage = 'Registration failed. Please try again.';
			}
		} finally {
			isSubmitting = false;
		}
	}
</script>

<svelte:head>
	<title>Register | Game Library</title>
</svelte:head>

<div class="mx-auto mt-10 max-w-lg rounded-2xl border border-black bg-white p-8 shadow-xl">
	<div class="mb-8 text-center">
		<h1 class="text-2xl font-bold text-black">Create your account</h1>
		<p class="mt-1 text-sm text-gray-500">Track your backlog, import from Steam, and rate games</p>
	</div>

	{#if errorMessage}
		<div
			role="alert"
			class="mb-6 rounded-lg border border-red-800 bg-red-200 px-4 py-3 text-sm text-red-800"
		>
			{errorMessage}
		</div>
	{/if}

	<SocialAuthButtons label="Sign up with" />

	<div class="relative my-6">
		<div class="absolute inset-0 flex items-center">
			<div class="w-full border-t border-slate-800"></div>
		</div>
		<div class="relative flex justify-center text-xs uppercase">
			<span class="bg-white px-3 text-gray-500">Or register with email</span>
		</div>
	</div>

	<form onsubmit={handleSubmit} class="space-y-4">
		<div>
			<label for="username" class="mb-1 block text-sm font-medium text-black"> Username </label>
			<input
				id="username"
				type="text"
				required
				minlength="3"
				maxlength="32"
				autocomplete="username"
				bind:value={username}
				placeholder="username"
				class="w-full rounded-lg border-black bg-gray-100 text-sm text-black placeholder-gray-500 focus:border-blue-500 focus:bg-white focus:ring-blue-500"
			/>
		</div>

		<div>
			<label for="email" class="mb-1 block text-sm font-medium text-black"> Email address </label>
			<input
				id="email"
				type="email"
				required
				autocomplete="email"
				bind:value={email}
				placeholder="user@email.com"
				class="w-full rounded-lg border-black bg-gray-100 text-sm text-black placeholder-gray-500 focus:border-blue-500 focus:bg-white focus:ring-blue-500"
			/>
		</div>

		<div>
			<label for="password" class="mb-1 block text-sm font-medium text-black"> Password </label>
			<input
				id="password"
				type="password"
				required
				minlength="16"
				maxlength="128"
				autocomplete="new-password"
				bind:value={password}
				placeholder="At least 16 characters"
				class="w-full rounded-lg border-black bg-gray-100 text-sm text-black placeholder-gray-500 focus:border-blue-500 focus:bg-white focus:ring-blue-500"
			/>
		</div>

		<div>
			<label for="confirmPassword" class="mb-1 block text-sm font-medium text-black">
				Confirm password
			</label>
			<input
				id="confirmPassword"
				type="password"
				required
				minlength="16"
				maxlength="128"
				autocomplete="new-password"
				bind:value={confirmPassword}
				placeholder="Repeat your password"
				class="w-full rounded-lg border-black bg-gray-100 text-sm text-black placeholder-gray-500 focus:border-blue-500 focus:bg-white focus:ring-blue-500"
			/>
		</div>

		<button
			type="submit"
			disabled={isSubmitting}
			class="mt-2 w-full cursor-pointer rounded-lg bg-black px-4 py-2.5 text-sm font-medium text-white transition-colors hover:bg-blue-500 disabled:opacity-50"
		>
			{isSubmitting ? 'Creating account...' : 'Create account'}
		</button>
	</form>

	<p class="mt-6 text-center text-sm text-gray-500">
		Already have an account?
		<a href={resolve('/login')} class="font-medium text-black hover:text-blue-500">Sign in</a>
	</p>
</div>
