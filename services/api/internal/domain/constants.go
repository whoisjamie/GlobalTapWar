package domain

import "time"

// War Lifecycle
const (
	WarInterval             = 10 * time.Minute
	TapWindow               = 5 * time.Second
	SubmitGraceWindow       = 20 * time.Second
	LeaderboardPollInterval = 1 * time.Second
)

// War Types
const (
	WarTypeGlobal = "global"
)

// War Status
const (
	WarStatusScheduled = "scheduled"
	WarStatusActive    = "active"
	WarStatusEnded     = "ended"
)

// Anti-Cheat
const (
	MaxTapsPerSecond = 30 // Allow slightly more than humanly possible (25 is high end)
)

// Rules
const (
	FreeAttemptReset = "UTC Midnight"
)
