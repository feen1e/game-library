import {
	type ApiMessageResponse,
	type LibraryGameResult,
	type UserStatsResult,
	type ApiErrorResponse,
	type LoginRequest,
	type RegisterRequest,
	type SetCredentialsRequest,
	type UpsertGameLogRequest,
	type RatingDistributionResult,
	type SingleReview,
	type GetReviewsParams,
	type UserAuthInfo,
	type GameDetails,
	type UserGameLog,
	type GameSummary
} from './types';

export class ApiError extends Error {
	status: number;

	constructor(status: number, message: string) {
		super(message);
		this.name = 'ApiError';
		this.status = status;
	}
}

type FetchFunc = typeof fetch;

export function createApiClient(customFetch: FetchFunc = fetch) {
	async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
		const headers = new Headers(options.headers);

		if (options.body && !headers.has('Content-Type')) {
			headers.set('Content-Type', 'application/json');
		}

		const response = await customFetch(`/api/v1${path}`, {
			...options,
			headers
		});

		const contentType = response.headers.get('content-type');
		const isJson = contentType && contentType.includes('application/json');
		const data = isJson ? await response.json() : null;

		if (!response.ok) {
			const errorMessage =
				(data as ApiErrorResponse)?.error || `Request failed with status ${response.status}`;
			throw new ApiError(response.status, errorMessage);
		}

		return data as T;
	}

	return {
		auth: {
			register: (body: RegisterRequest) =>
				request<ApiMessageResponse>('/auth/register', {
					method: 'POST',
					body: JSON.stringify(body)
				}),

			login: (body: LoginRequest) =>
				request<ApiMessageResponse>('/auth/login', {
					method: 'POST',
					body: JSON.stringify(body)
				}),

			logout: () =>
				request<ApiMessageResponse>('/auth/logout', {
					method: 'POST'
				}),

			setCredentials: (body: SetCredentialsRequest) =>
				request<ApiMessageResponse>('/me/credentials', {
					method: 'POST',
					body: JSON.stringify(body)
				})
		},

		profile: {
			getMe: () => request<UserStatsResult>('/me'),
			getMyAuthInfo: () => request<UserAuthInfo>('/me/accounts'),
			getMyLibrary: () => request<LibraryGameResult[]>('/me/library'),
			getByUsername: (username: string) =>
				request<UserStatsResult>(`/profile/${encodeURIComponent(username)}`),
			getLibraryByUsername: (username: string) =>
				request<LibraryGameResult[]>(`/profile/${encodeURIComponent(username)}/library`)
		},

		games: {
			getById: (game_id: number) => request<GameDetails>(`/games/${game_id}`),
			search: (query: string) => {
				const params = new URLSearchParams({ q: query });
				console.log(params.toString());
				return request<GameSummary[]>(`/games/search?${params.toString()}`);
			}
		},

		logs: {
			getMine: (game_id: number) => request<UserGameLog>(`/me/logs/${game_id}`),
			upsert: (body: UpsertGameLogRequest) =>
				request<ApiMessageResponse>(`/me/logs`, {
					method: 'POST',
					body: JSON.stringify(body)
				}),
			delete: (game_id: number) =>
				request<ApiMessageResponse>(`/me/logs/${game_id}`, {
					method: 'DELETE'
				})
		},

		reviews: {
			getRatings: (game_id: number) =>
				request<RatingDistributionResult>(`/games/${game_id}/ratings`),

			getForGame: (game_id: number, params: GetReviewsParams) => {
				const query = new URLSearchParams({
					sort: params.sort,
					page: String(params.page ?? 1),
					limit: String(params.limit ?? 20)
				});
				if (params.rating !== undefined) {
					query.set('rating', String(params.rating));
				}
				return request<SingleReview[]>(`/games/${game_id}/reviews?${query.toString()}`);
			},

			giveKudos: (game_id: number, review_user_id: string) =>
				request<ApiMessageResponse>(
					`/me/kudos/game/${game_id}/review/${encodeURIComponent(review_user_id)}`,
					{ method: 'POST' }
				),

			removeKudos: (game_id: number, review_user_id: string) =>
				request<ApiMessageResponse>(
					`/me/kudos/game/${game_id}/review/${encodeURIComponent(review_user_id)}`,
					{ method: 'DELETE' }
				)
		},

		imports: {
			steam: () =>
				request<ApiMessageResponse>('/me/import/steam', {
					method: 'POST'
				})
		}
	};
}

export const api = createApiClient();
