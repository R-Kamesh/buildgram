export interface MediaView {
  id: string;
  status: "processing" | "ready" | "failed";
  width?: number;
  height?: number;
  blurhash?: string;
  urls?: { sm: string; md: string; lg: string };
  error?: string;
}

export interface UserMini {
  id: number;
  username: string;
  displayName: string;
  avatarUrl?: string;
  avatarBlurhash?: string;
}

export interface UserView extends UserMini {
  bio: string;
  followersCount: number;
  followingCount: number;
  postsCount: number;
  isFollowing: boolean;
  followsYou: boolean;
  isMe: boolean;
  createdAt: string;
}

export interface Post {
  id: number;
  author: UserMini;
  media: MediaView;
  caption: string;
  likeCount: number;
  commentCount: number;
  likedByMe: boolean;
  createdAt: string;
}

export interface Comment {
  id: number;
  postId: number;
  author: UserMini;
  body: string;
  createdAt: string;
}

export interface Notification {
  id: number;
  kind: "like" | "comment" | "follow";
  actor: UserMini;
  postId?: number;
  postThumb?: string;
  read: boolean;
  createdAt: string;
}

export interface Page<T> {
  items: T[];
  nextCursor?: string;
}

export interface AuthResponse {
  accessToken: string;
  expiresAt: string;
  user: UserView;
}
