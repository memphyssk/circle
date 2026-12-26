package app

import (
	"errors"
	"time"
)

const (
	generalDailyLimit   = 20
	linkedInInviteLimit = 20
	xFollowLimit        = 5
	maxDailyCards       = generalDailyLimit + linkedInInviteLimit + xFollowLimit
)

// Classification is based on the action itself. The same limits apply to
// Discover and manual cards, with or without a note, and to next-day retries.
type dailyPool uint8

const (
	generalPool dailyPool = iota
	invitationPool
	followPool
)

func (c Card) pool() dailyPool {
	switch c.Kind {
	case "invitation", "connect":
		return invitationPool
	case "follow":
		return followPool
	default:
		return generalPool
	}
}

type dailyCounts struct {
	general, nonPosts, invitations, follows int
}

// Each card reserves its slot until the Mac's next local day, independent
// of its status. Changing an approval or retrying today reuses that slot.
func (b *Board) countDay(today string) (n dailyCounts) {
	for i := range b.Cards {
		c := &b.Cards[i]
		if c.Day != today {
			continue
		}
		switch c.pool() {
		case invitationPool:
			n.invitations++
		case followPool:
			n.follows++
		default:
			n.general++
			if c.Kind != "post" {
				n.nonPosts++
			}
		}
	}
	return n
}

func (b *Board) availableSlot(c Card, t time.Time, preparing bool) (int, error) {
	today := day(t)
	posts := 0
	for i := range b.Cards {
		o := &b.Cards[i]
		if o.Day != today || c.Network != o.Network {
			continue
		}
		if o.Kind == "post" {
			posts++
		}
		if c.URL != "" && c.Kind == o.Kind && c.URL == o.URL && c.Target == o.Target {
			return 0, errors.New("That suggestion is already on today’s list.")
		}
	}
	n := b.countDay(today)
	switch c.pool() {
	case invitationPool:
		if n.invitations >= b.growthPolicy().LinkedInLimit {
			return 0, errors.New("Today’s LinkedIn invitation limit has been reached.")
		}
		return n.invitations + 1, nil
	case followPool:
		if n.follows >= b.growthPolicy().XLimit {
			return 0, errors.New("Today’s X follow limit has been reached.")
		}
		return n.follows + 1, nil
	}
	if n.general >= generalDailyLimit {
		return 0, errors.New("Today’s 20 regular cards are reserved. Denied cards still count.")
	}
	if preparing && n.general >= b.reviewLimit() {
		return 0, errReviewBudget
	}
	if posts >= 4 && c.Kind == "post" {
		return 0, errors.New("All four post slots for this network are reserved today.")
	}
	return n.general + 1, nil
}
