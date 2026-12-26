package app

import "time"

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
	_ = preparing
	for i := range b.Cards {
		o := &b.Cards[i]
		if o.Day != today {
			continue
		}
	}
	n := b.countDay(today)
	if c.pool() == invitationPool {
		return n.invitations + 1, nil
	}
	if c.pool() == followPool {
		return n.follows + 1, nil
	}
	return n.general + 1, nil
}
