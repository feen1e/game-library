// enums
export type LogStatus =
	'backlog' | 'playing' | 'played' | 'completed' | 'retired' | 'shelved' | 'dropped' | 'wishlist';
export type AuthProvider = 'steam' | 'google';
export type LibrarySort = 'updated' | 'playtime' | 'rating' | 'title';
export type ReviewSortMode = 'kudos' | 'time';
export type ProfileHref = '/me';
export type LibraryHref = '/me/library';
export type ListsHref = '/me/lists';
export type FollowersHref = '/me/followers';
export type FollowingHref = '/me/following';
export type ReviewsHref = '/me/reviews';

export const FEED_PAGE_SIZE = 20;
export const REVIEWS_PAGE_SIZE = 20;
export const FOLLOWS_PAGE_SIZE = 20;
export const FEED_PREVIEW_COUNT = 5;

// standard api responses
export interface ApiMessageResponse {
	message: string;
}

export interface ApiErrorResponse {
	error: string;
}

// steam import
export type ImportState = 'queued' | 'running' | 'completed' | 'failed';
export type ImportReason =
	'private_profile' | 'empty_or_private' | 'steam_unavailable' | 'internal_error';

export interface ImportStatus {
	state: ImportState;
	reason?: ImportReason;
	imported: number;
	skipped: number;
	updated_at: string;
}

export interface ImportStatusResponse {
	library: ImportStatus | null;
	wishlist: ImportStatus | null;
}

// account and profile requests
export interface UpdateProfileRequest {
	bio: string;
}

export interface DeleteAccountRequest {
	password?: string;
	confirm_username: string;
}

// auth requests
export interface RegisterRequest {
	username: string;
	email: string;
	password: string;
}

export interface LoginRequest {
	identifier: string;
	password: string;
}

export interface SetCredentialsRequest {
	email: string;
	password: string;
}

export interface ChangeUsernameRequest {
	username: string;
}

export interface ChangeEmailRequest {
	email: string;
	current_password: string;
}

export interface ChangePasswordRequest {
	current_password: string;
	new_password: string;
}

// profile and library
export interface UserStatsResult {
	username: string;
	avatar_url?: string | null;
	bio: string;
	total_games: number;
	backlog_games: number;
	playing_games: number;
	played_games: number;
	completed_games: number;
	retired_games: number;
	shelved_games: number;
	dropped_games: number;
	wishlist_games: number;
	total_playtime_hours: number;
}

export interface LibraryGameResult {
	game_id: number;
	title: string;
	cover_url: string;
	status: LogStatus;
	rating?: number | null;
	playtime: number;
	updated_at: string;
}

export interface UserAuthInfo {
	email: string;
	has_password: boolean;
	linked_providers: AuthProvider[];
}

// user logs
export interface UpsertGameLogRequest {
	game_id: number;
	status: LogStatus;
	rating?: number | null;
	review?: string | null;
	playtime?: string;
	contains_spoiler?: boolean;
}

export interface UserGameLog {
	game_id: number;
	status: LogStatus;
	rating?: number | null;
	review?: string | null;
	playtime: number;
	contains_spoiler: boolean;
	updated_at: string;
}

// reviews and ratings
export interface RatingDistributionResult {
	average_rating: number;
	total_ratings: number;
	rating_counts: Record<string, number>;
}

export interface SingleReview {
	user_id: string;
	username: string;
	avatar_url?: string | null;
	rating?: number | null;
	review: string;
	contains_spoiler: boolean;
	kudos_count: number;
	has_kudos: boolean;
	updated_at: string;
}

export interface GetReviewsParams {
	sort: ReviewSortMode;
	page?: number;
	limit?: number;
	rating?: number;
}

export interface UserReviewResult {
	game_id: number;
	game_title: string;
	cover_url: string;
	rating?: number | null;
	review: string;
	contains_spoiler: boolean;
	updated_at: string;
}

// games and search
export interface GameSummary {
	id: number;
	name: string;
	cover_url?: string;
	release_date?: string | null;
	year?: number;
}

export interface GameDetails {
	id: number;
	title: string;
	cover_url?: string | null;
	summary?: string | null;
	release_date?: string | null;
	genres?: string[];
	platforms?: string[];
	developers?: string[];
	publishers?: string[];
	screenshots?: string[];
}

// follows
export interface FollowStatsResult {
	followers_count: number;
	following_count: number;
	is_following: boolean;
}

export interface FollowUserItem {
	username: string;
	avatar_url?: string | null;
	bio?: string;
	followed_at: string;
}

// lists
export interface ListSummary {
	id: string;
	title: string;
	description?: string;
	game_count: number;
	created_at: string;
	updated_at: string;
	contains_game?: boolean;
}

export interface ListGameItem {
	game_id: number;
	title: string;
	cover_url: string;
	order_index: number;
	added_at: string;
}

export interface ListDetails {
	id: string;
	user_id: string;
	username: string;
	title: string;
	description: string;
	created_at: string;
	updated_at: string;
	games: ListGameItem[];
}

export interface CreateOrUpdateListRequest {
	title: string;
	description: string;
}

// feed
export interface FeedGameItem {
	game_id: number;
	title: string;
	cover_url: string;
	rating?: number | null;
}

export interface FeedItemResult {
	event_type: 'library' | 'review';
	username: string;
	avatar_url?: string | null;
	status: LogStatus;
	game_count: number;
	games: FeedGameItem[];
	rating?: number | null;
	review?: string;
	contains_spoiler?: boolean;
	updated_at: string;
}

// for homepage
export interface PopularGameResult {
	game_id: number;
	title: string;
	cover_url: string;
	recent_players: number;
	total_players: number;
	average_rating?: number | null;
}

export interface PopularReviewResult {
	user_id: string;
	username: string;
	avatar_url?: string | null;
	game_id: number;
	game_title: string;
	cover_url: string;
	rating?: number | null;
	review: string;
	contains_spoiler: boolean;
	kudos_count: number;
	has_kudos: boolean;
	updated_at: string;
}

export interface LibraryQuery {
	page?: number;
	limit?: number;
	status?: LogStatus | 'all';
	q?: string;
	sort?: LibrarySort;
}

export interface LibraryPageResult {
	games: LibraryGameResult[];
	// number of games matching the status and search filters
	total: number;
	// number of games per status (and "all") matching the search filter
	counts: Record<LogStatus | 'all', number>;
}

export interface FavoriteGame {
	game_id: number;
	title: string;
	cover_url: string;
	position: number;
}

export const MAX_FAVORITE_GAMES = 5;
