package platform

import "context"

// FollowLister is optional: the logins (Twitch) or slugs (Kick) of the
// channels the account follows, lowercase, newest follow first where the
// platform says. Twitch and Kick.
type FollowLister interface {
	FollowedChannels(ctx context.Context, s Session) ([]string, error)
}
