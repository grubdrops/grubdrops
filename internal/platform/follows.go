package platform

import "context"

// FollowLister is optional: the logins (Twitch) or slugs (Kick) of the
// channels the account follows, lowercase, newest follow first where the
// platform says. Twitch and Kick. enough, when not nil, is asked after each
// page with the names so far; true stops the walk there.
type FollowLister interface {
	FollowedChannels(ctx context.Context, s Session, enough func([]string) bool) ([]string, error)
}
