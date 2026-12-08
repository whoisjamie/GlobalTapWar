package rediskeys

import (
	"fmt"
)

const prefix = "gtw:v1:"

// CurrentWarKey returns the key for the current war ID pointer.
func CurrentWarKey() string {
	return prefix + "war:current"
}

// NextWarKey returns the key for the next war ID pointer.
func NextWarKey() string {
	return prefix + "war:next"
}

// WarMetaKey returns the key for a war's metadata hash.
func WarMetaKey(warID int64) string {
	return fmt.Sprintf("%swar:%d:meta", prefix, warID)
}

// WarLeaderboardKey returns the key for a war's leaderboard ZSET.
func WarLeaderboardKey(warID int64) string {
	return fmt.Sprintf("%swar:%d:leaderboard", prefix, warID)
}

// WarParticipantsKey returns the key for a war's participant SET.
func WarParticipantsKey(warID int64) string {
	return fmt.Sprintf("%swar:%d:participants", prefix, warID)
}

// WarSubmittedKey returns the key guarding duplicate submissions.
func WarSubmittedKey(warID, userID int64) string {
	return fmt.Sprintf("%swar:%d:submitted:%d", prefix, warID, userID)
}

func WarSessionKey(sessionID string) string {
	return fmt.Sprintf("%swar:session:%s", prefix, sessionID)
}

func WarGroupLeaderboardKey(warID, groupID int64) string {
	return fmt.Sprintf("%swar:%d:group:%d:leaderboard", prefix, warID, groupID)
}

// UserFreeAttemptKey returns the key for tracking a user's daily free attempt.
// Date should be YYYY-MM-DD.
func UserFreeAttemptKey(userID int64, date string) string {
	return fmt.Sprintf("%suser:%d:free_entry:%s", prefix, userID, date)
}

// UserCooldownKey returns the key for user operation cooldowns.
func UserCooldownKey(userID int64, action string) string {
	return fmt.Sprintf("%suser:%d:cooldown:%s", prefix, userID, action)
}

// IPRateLimitKey returns the key for IP-based rate limiting.
func IPCooldownKey(ip, action string) string {
	return fmt.Sprintf("gtw:v1:ratelimit:ip:%s:%s", ip, action)
}

func UserCreditsKey(userID int64) string {
	return fmt.Sprintf("gtw:v1:user:%d:credits", userID)
}

// EntitlementsKey returns the key for cached user entitlements.
func EntitlementsKey(userID int64) string {
	return fmt.Sprintf("%suser:%d:entitlements", prefix, userID)
}
