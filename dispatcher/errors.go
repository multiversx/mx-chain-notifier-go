package dispatcher

import "errors"

// ErrTooManySubscriptions signals that a subscribe event would exceed the subscriptions limit of a dispatcher
var ErrTooManySubscriptions = errors.New("too many subscriptions")

// ErrPushMessageTooLarge signals that the events message for a subscriber is larger than the max message size
var ErrPushMessageTooLarge = errors.New("push message too large")

// ErrSubscriptionEntryTooLarge signals that a subscription entry exceeds the maximum allowed size
var ErrSubscriptionEntryTooLarge = errors.New("subscription entry too large")
