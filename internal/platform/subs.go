package platform

import (
	"context"
	"time"
)

// SubKind is how a subscription was paid for.
type SubKind string

const (
	SubPaid  SubKind = "paid"
	SubPrime SubKind = "prime"
	SubGift  SubKind = "gift"
)

// Subscription is one active subscription the account holds on a channel.
type Subscription struct {
	Channel     string    // login (Twitch) or slug (Kick), lowercase
	DisplayName string    // channel name as the platform shows it
	Tier        string    // Twitch "1000", "2000", "3000"; empty on Kick
	Kind        SubKind   // paid, prime or gift
	Gifter      string    // who gifted it; empty when unknown or not a gift
	EndsAt      time.Time // zero = unknown
	RenewsAt    time.Time // zero = does not renew by itself
}

// SubscriptionLister is optional: the account's active subscriptions,
// gifted ones included. Twitch and Kick.
type SubscriptionLister interface {
	Subscriptions(ctx context.Context, s Session) ([]Subscription, error)
}

// FollowLister is optional: the logins (Twitch) or slugs (Kick) of the
// channels the account follows, lowercase. Twitch and Kick.
type FollowLister interface {
	FollowedChannels(ctx context.Context, s Session) ([]string, error)
}
