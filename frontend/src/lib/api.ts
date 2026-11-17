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
	type GameSummary,
	type FollowStatsResult,
	type UserReviewResult,
	type ChangeEmailRequest,
	type ChangePasswordRequest,
	type ChangeUsernameRequest,
	type ListSummary,
	type CreateOrUpdateListRequest,
	type FeedItemResult,
	type ListDetails,
	type FollowUserItem,
	type PopularGameResult,
	type PopularReviewResult,
	type ImportStatusResponse,
	type UpdateProfileRequest,
	type DeleteAccountRequest,
	type AuthProvider,
	type LibraryQuery,
	type LibraryPageResult,
	type FavoriteGame
} from './types';

export function libraryQueryString(query: LibraryQuery = {}): string {
	const params = new URLSearchParams();
	if (query.page) params.set('page', String(query.page));
	if (query.limit) params.set('limit', String(query.limit));
	if (query.status && query.status !== 'all') params.set('status', query.status);
	if (query.q?.trim()) params.set('q', query.q.trim());
	if (query.sort) params.set('sort', query.sort);
	const qs = params.toString();
	return qs ? `?${qs}` : '';
}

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
				}),

			changeUsername: (body: ChangeUsernameRequest) =>
				request<ApiMessageResponse>('/me/username', {
					method: 'PATCH',
					body: JSON.stringify(body)
				}),

			changeEmail: (body: ChangeEmailRequest) =>
				request<ApiMessageResponse>('/me/email', {
					method: 'PATCH',
					body: JSON.stringify(body)
				}),

			changePassword: (body: ChangePasswordRequest) =>
				request<ApiMessageResponse>('/me/password', {
					method: 'PATCH',
					body: JSON.stringify(body)
				}),

			deleteAccount: (body: DeleteAccountRequest) =>
				request<ApiMessageResponse>('/me', {
					method: 'DELETE',
					body: JSON.stringify(body)
				}),

			unlinkProvider: (provider: AuthProvider) =>
				request<ApiMessageResponse>(`/me/accounts/${provider}`, { method: 'DELETE' })
		},

		profile: {
			getMe: () => request<UserStatsResult>('/me'),
			updateProfile: (body: UpdateProfileRequest) =>
				request<ApiMessageResponse>('/me/profile', {
					method: 'PATCH',
					body: JSON.stringify(body)
				}),
			getMyAuthInfo: () => request<UserAuthInfo>('/me/accounts'),
			getMyLibrary: (query?: LibraryQuery) =>
				request<LibraryPageResult>(`/me/library${libraryQueryString(query)}`),
			getMyFollowStats: () => request<FollowStatsResult>('/me/follow-stats'),
			getMyFavorites: () => request<FavoriteGame[]>('/me/favorites'),
			setMyFavorites: (gameIds: number[]) =>
				request<ApiMessageResponse>('/me/favorites', {
					method: 'PUT',
					body: JSON.stringify({ game_ids: gameIds })
				}),
			getMyRecentLibrary: () => request<LibraryGameResult[]>('/me/library/recent'),
			getMyRecentReviews: () => request<UserReviewResult[]>('/me/reviews/recent'),
			getMyRecentLists: () => request<ListSummary[]>('/me/lists/recent'),
			getMyLists: (game_id?: number) =>
				request<ListSummary[]>(
					game_id === undefined ? '/me/lists' : `/me/lists?game_id=${game_id}`
				),
			getMyReviews: (page = 1, limit = 20) =>
				request<UserReviewResult[]>(`/me/reviews?page=${page}&limit=${limit}`),
			getMyFollowers: (page = 1, limit = 20) =>
				request<FollowUserItem[]>(`/me/followers?page=${page}&limit=${limit}`),
			getMyFollowing: (page = 1, limit = 20) =>
				request<FollowUserItem[]>(`/me/following?page=${page}&limit=${limit}`),

			getByUsername: (username: string) =>
				request<UserStatsResult>(`/profile/${encodeURIComponent(username)}`),
			getLibraryByUsername: (username: string, query?: LibraryQuery) =>
				request<LibraryPageResult>(
					`/profile/${encodeURIComponent(username)}/library${libraryQueryString(query)}`
				),
			getFavorites: (username: string) =>
				request<FavoriteGame[]>(`/profile/${encodeURIComponent(username)}/favorites`),
			getFollowStats: (username: string) =>
				request<FollowStatsResult>(`/profile/${encodeURIComponent(username)}/follow-stats`),
			getRecentLibrary: (username: string) =>
				request<LibraryGameResult[]>(`/profile/${encodeURIComponent(username)}/library/recent`),
			getRecentReviews: (username: string) =>
				request<UserReviewResult[]>(`/profile/${encodeURIComponent(username)}/reviews/recent`),
			follow: (username: string) =>
				request<ApiMessageResponse>(`/profile/${encodeURIComponent(username)}/follow`, {
					method: 'POST'
				}),
			unfollow: (username: string) =>
				request<ApiMessageResponse>(`/profile/${encodeURIComponent(username)}/follow`, {
					method: 'DELETE'
				}),
			getRecentLists: (username: string) =>
				request<ListSummary[]>(`/profile/${encodeURIComponent(username)}/lists/recent`),
			getLists: (username: string) =>
				request<ListSummary[]>(`/profile/${encodeURIComponent(username)}/lists`),
			getReviews: (username: string, page = 1, limit = 20) =>
				request<UserReviewResult[]>(
					`/profile/${encodeURIComponent(username)}/reviews?page=${page}&limit=${limit}`
				),
			getFollowers: (username: string, page = 1, limit = 20) =>
				request<FollowUserItem[]>(
					`/profile/${encodeURIComponent(username)}/followers?page=${page}&limit=${limit}`
				),
			getFollowing: (username: string, page = 1, limit = 20) =>
				request<FollowUserItem[]>(
					`/profile/${encodeURIComponent(username)}/following?page=${page}&limit=${limit}`
				)
		},

		games: {
			getById: (game_id: number) => request<GameDetails>(`/games/${game_id}`),
			search: (query: string) => {
				const params = new URLSearchParams({ q: query });
				// console.log(params.toString());
				return request<GameSummary[]>(`/games/search?${params.toString()}`);
			},
			getRecentReleases: () => request<GameSummary[]>('/games/recent-releases'),
			getUpcomingReleases: () => request<GameSummary[]>('/games/upcoming-releases'),
			getPopular: () => request<PopularGameResult[]>('/games/popular')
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
				),
			getPopular: () => request<PopularReviewResult[]>('/reviews/popular')
		},

		imports: {
			steam: () =>
				request<ApiMessageResponse>('/me/import/steam', {
					method: 'POST'
				}),
			steamWishlist: () =>
				request<ApiMessageResponse>('/me/import/steam/wishlist', {
					method: 'POST'
				}),
			steamStatus: () => request<ImportStatusResponse>('/me/import/steam/status')
		},

		lists: {
			get: (list_id: string) => request<ListDetails>(`/lists/${encodeURIComponent(list_id)}`),
			create: (body: CreateOrUpdateListRequest) =>
				request<ListSummary>('/me/lists', { method: 'POST', body: JSON.stringify(body) }),
			update: (list_id: string, body: CreateOrUpdateListRequest) =>
				request<ApiMessageResponse>(`/me/lists/${encodeURIComponent(list_id)}`, {
					method: 'PATCH',
					body: JSON.stringify(body)
				}),
			delete: (list_id: string) =>
				request<ApiMessageResponse>(`/me/lists/${encodeURIComponent(list_id)}`, {
					method: 'DELETE'
				}),
			addGame: (list_id: string, game_id: number) =>
				request<ApiMessageResponse>(`/me/lists/${encodeURIComponent(list_id)}/games`, {
					method: 'POST',
					body: JSON.stringify({ game_id })
				}),
			removeGame: (list_id: string, game_id: number) =>
				request<ApiMessageResponse>(`/me/lists/${encodeURIComponent(list_id)}/games/${game_id}`, {
					method: 'DELETE'
				}),
			reorder: (list_id: string, game_ids: number[]) =>
				request<ApiMessageResponse>(`/me/lists/${encodeURIComponent(list_id)}/games/reorder`, {
					method: 'PUT',
					body: JSON.stringify({ game_ids })
				})
		},

		feed: {
			getRecent: () => request<FeedItemResult[]>('/me/feed/recent'),
			get: (page = 1, limit = 20) =>
				request<FeedItemResult[]>(`/me/feed?page=${page}&limit=${limit}`)
		}
	};
}

export const api = createApiClient();
