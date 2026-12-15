package main

import (
	"fmt"
	"sort"
	"time"
)

// Emit at most one highest-urgency reminder per model/date per observation.
// If several thresholds elapsed during an offline period, emit the current tier,
// not a burst of stale reminders. Date changes get a fresh reminder identity.
func lifeReminders(v lifeState, now time.Time) (lifeState, []lifeEvent) {
	next := v
	next.Reminders = map[string]int{}

	var events []lifeEvent
	ids := make([]string, 0, len(v.Models))
	for id := range v.Models {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		m := v.Models[id]
		if m.Retirement <= 0 || m.Status == "retired" {
			continue
		}
		key := fmt.Sprintf("%s@%d", id, m.Retirement)
		prev, seen := v.Reminders[key]
		if seen {
			next.Reminders[key] = prev
		}
		until := time.Unix(m.Retirement, 0).Sub(now)
		if until <= 0 {
			if (!seen || prev != -1) && (seen || until >= -30*24*time.Hour) {
				next.Reminders[key] = -1
				events = append(events, lifeEvent{At: now.Unix(), Kind: "retirement-date-reached", Model: id, Detail: lifeRetireDetail(m) + "; service status not independently confirmed"})
			}
			continue
		}
		days := int((until + 24*time.Hour - 1) / (24 * time.Hour))
		tier := 0
		for _, d := range []int{30, 14, 7, 1} {
			if days <= d {
				tier = d
			}
		}
		if tier == 0 {
			continue
		}
		if seen && prev <= tier {
			continue
		}
		next.Reminders[key] = tier
		events = append(events, lifeEvent{At: now.Unix(), Kind: fmt.Sprintf("retirement-within-%dd", tier), Model: id, Detail: fmt.Sprintf("%d day(s) remaining; %s", days, lifeRetireDetail(m))})
	}
	next.Events = append(append([]lifeEvent(nil), v.Events...), events...)
	if len(next.Events) > 100 {
		next.Events = next.Events[len(next.Events)-100:]
	}
	return next, events
}
