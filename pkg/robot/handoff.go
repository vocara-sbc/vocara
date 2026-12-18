// Package robot contains the small, transport-level contracts shared by the
// robot flow editor, FreeSWITCH dialplan and call control.
package robot

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const (
	// HandoffPrefix identifies an internal robot-to-human handoff destination.
	// It is intentionally non-numeric so it cannot collide with a normal DID
	// or agent extension.
	HandoffPrefix = "vocara_robot_handoff_"

	// QueueHandoffDigitsPattern matches an explicit tenant/queue/skill selection.
	QueueHandoffDigitsPattern = `vocara_robot_handoff_t\d+_q\d+_s\d+`

	// RouteHandoffDigitsPattern matches a tenant/reception-route selection.
	// The route's current queue and skill configuration is resolved by callctrl.
	RouteHandoffDigitsPattern = `vocara_robot_handoff_t\d+_r\d+`

	// HandoffDigitsPattern is the unanchored regular-expression fragment used
	// in FreeSWITCH XML dialplan expressions.
	HandoffDigitsPattern = QueueHandoffDigitsPattern + `|` + RouteHandoffDigitsPattern
)

var (
	handoffTargetRegexp      = regexp.MustCompile(`^vocara_robot_handoff_t(\d+)_q(\d+)_s(\d+)$`)
	routeHandoffTargetRegexp = regexp.MustCompile(`^vocara_robot_handoff_t(\d+)_r(\d+)$`)
)

// HandoffTarget carries the tenant, queue and skill group selected in a flow
// transfer node. Zero IDs represent an incomplete editor selection.
type HandoffTarget struct {
	TenantID     int64
	QueueID      int64
	SkillGroupID int64
}

// RouteHandoffTarget carries the tenant and reception route selected in a
// flow transfer node. Zero IDs represent an incomplete editor selection.
type RouteHandoffTarget struct {
	TenantID int64
	RouteID  int64
}

// IsHandoffDestination reports whether destination uses the reserved robot
// handoff prefix, including a malformed value with that prefix.
func IsHandoffDestination(destination string) bool {
	return strings.HasPrefix(destination, HandoffPrefix)
}

// FormatHandoffTarget encodes a queue/skill selection as a routable internal
// destination. The returned value is not a telephone number and must only be
// used by the internal SBC-to-Agent route.
func FormatHandoffTarget(target HandoffTarget) string {
	return fmt.Sprintf("%st%d_q%d_s%d", HandoffPrefix, target.TenantID, target.QueueID, target.SkillGroupID)
}

// ParseHandoffTarget parses and validates a complete queue/skill handoff destination.
func ParseHandoffTarget(destination string) (HandoffTarget, bool) {
	matches := handoffTargetRegexp.FindStringSubmatch(strings.TrimSpace(destination))
	if len(matches) != 4 {
		return HandoffTarget{}, false
	}
	values := make([]int64, 3)
	for i, raw := range matches[1:] {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value <= 0 {
			return HandoffTarget{}, false
		}
		values[i] = value
	}
	return HandoffTarget{TenantID: values[0], QueueID: values[1], SkillGroupID: values[2]}, true
}

// FormatRouteHandoffTarget encodes a reception-route selection as an internal
// destination. The access number itself is never dialed through a carrier.
func FormatRouteHandoffTarget(target RouteHandoffTarget) string {
	return fmt.Sprintf("%st%d_r%d", HandoffPrefix, target.TenantID, target.RouteID)
}

// ParseRouteHandoffTarget parses and validates a complete route handoff destination.
func ParseRouteHandoffTarget(destination string) (RouteHandoffTarget, bool) {
	matches := routeHandoffTargetRegexp.FindStringSubmatch(strings.TrimSpace(destination))
	if len(matches) != 3 {
		return RouteHandoffTarget{}, false
	}
	values := make([]int64, 2)
	for i, raw := range matches[1:] {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value <= 0 {
			return RouteHandoffTarget{}, false
		}
		values[i] = value
	}
	return RouteHandoffTarget{TenantID: values[0], RouteID: values[1]}, true
}
