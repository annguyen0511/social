package main

import "github.com/annguyen0511/social/internal/model"

// Named instantiations of Response and Pagination, used only by the Swagger
// annotations. Each gives the spec a named schema such as PostViewModelResponse,
// where writing Response[model.Post] directly would produce
// "main.Response-model_Post". They share the generic types' fields, so they
// cannot drift from what the server sends.

type MessageResponse Response[any] //@name MessageResponse

type UnreadCountViewModelResponse Response[unreadCount] //@name UnreadCountViewModelResponse

type UserRegisteredViewModelResponse Response[registeredUser]       //@name UserRegisteredViewModelResponse
type ForgotPasswordViewModelResponse Response[forgotPasswordResult] //@name ForgotPasswordViewModelResponse

type PostViewModelResponse Response[model.Post]                   //@name PostViewModelResponse
type UserViewModelResponse Response[model.User]                   //@name UserViewModelResponse
type UserProfileViewModelResponse Response[userProfile]           //@name UserProfileViewModelResponse
type FriendshipStatusViewModelResponse Response[friendshipStatus] //@name FriendshipStatusViewModelResponse
type LikeViewModelResponse Response[likeState]                    //@name LikeViewModelResponse
type SaveViewModelResponse Response[saveState]                    //@name SaveViewModelResponse
type RepostViewModelResponse Response[repostState]                //@name RepostViewModelResponse
type ConversationViewModelResponse Response[model.Conversation]   //@name ConversationViewModelResponse
type MessageViewModelResponse Response[model.Message]             //@name MessageViewModelResponse
type MessagePageViewModelResponse Response[messagePage]           //@name MessagePageViewModelResponse
type MemberViewModelListResponse Response[[]model.Member]         //@name MemberViewModelListResponse
type AddMembersViewModelResponse Response[addMembersResult]       //@name AddMembersViewModelResponse
type PushKeyViewModelResponse Response[pushKey]                   //@name PushKeyViewModelResponse

type FeedPostViewModelPagination Pagination[model.FeedPost]         //@name FeedPostViewModelPagination
type FollowViewModelPagination Pagination[model.Follow]             //@name FollowViewModelPagination
type UserViewModelPagination Pagination[model.User]                 //@name UserViewModelPagination
type UserSummaryViewModelPagination Pagination[model.UserSummary]   //@name UserSummaryViewModelPagination
type NotificationViewModelPagination Pagination[model.Notification] //@name NotificationViewModelPagination
type ConversationViewModelPagination Pagination[model.Conversation] //@name ConversationViewModelPagination

type FeedPostViewModelPaginationResponse Response[FeedPostViewModelPagination]         //@name FeedPostViewModelPaginationResponse
type FollowViewModelPaginationResponse Response[FollowViewModelPagination]             //@name FollowViewModelPaginationResponse
type UserViewModelPaginationResponse Response[UserViewModelPagination]                 //@name UserViewModelPaginationResponse
type UserSummaryViewModelPaginationResponse Response[UserSummaryViewModelPagination]   //@name UserSummaryViewModelPaginationResponse
type NotificationViewModelPaginationResponse Response[NotificationViewModelPagination] //@name NotificationViewModelPaginationResponse
type ConversationViewModelPaginationResponse Response[ConversationViewModelPagination] //@name ConversationViewModelPaginationResponse
