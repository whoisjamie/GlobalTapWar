# Redis Key Schema (v1)

**Global Prefix**: `gtw:v1:`

## 1. Naming Convention
- Segments separated by `:`.
- IDs are integers (e.g., `warID`, `userID`).
- Dates are `YYYY-MM-DD`.
- IPs are standard string representation.

## 2. Global State

### Current War Pointer
Tracks the ID of the currently active or scheduled war.
- **Key**: `gtw:v1:war:current`
- **Type**: String (Integer value)
- **TTL**: Persistent (until overwritten by new war scheduler)
- **Example**: `gtw:v1:war:current` -> `1024`

## 3. War Scope

### War Metadata
Cached metadata for quick access without DB hits.
- **Key**: `gtw:v1:war:{war_id}:meta`
- **Type**: Hash
- **Fields**:
  - `start_at` (Unix Timestamp)
  - `end_at` (Unix Timestamp)
  - `status` (scheduled/active/ended)
  - `type` (global/group)
- **TTL**: ~1 hour after war ends.
- **Example**: `gtw:v1:war:1024:meta`

### War Leaderboard
Real-time ranking of users based on taps.
- **Key**: `gtw:v1:war:{war_id}:leaderboard`
- **Type**: Sorted Set (ZSET)
- **Member**: `userID`
- **Score**: `taps` (Integer)
- **TTL**: ~24 hours after war ends (for results processing/viewing).
- **Example**: `gtw:v1:war:1024:leaderboard` -> `(member: 555, score: 120)`

### War Session
Server-owned state for one joined user's active match.
- **Key**: `gtw:v1:war:session:{session_id}`
- **Type**: Hash
- **Fields**: `war_id`, `user_id`, `entry_type`, `group_id`, `tap_total`, `last_seq`, `last_client_elapsed_ms`, `suspicious_score`, `finalized`
- **TTL**: ~24 hours.

### Group War Leaderboard
Overlay leaderboard for a Telegram group inside a global war.
- **Key**: `gtw:v1:war:{war_id}:group:{group_id}:leaderboard`
- **Type**: Sorted Set (ZSET)
- **Member**: `userID`
- **Score**: server-finalized taps
- **TTL**: ~24 hours after war ends.

### War Participants
Set of all user IDs who have entered the war. Used for quick existence checks or counting.
- **Key**: `gtw:v1:war:{war_id}:participants`
- **Type**: Set
- **Member**: `userID`
- **TTL**: ~24 hours after war ends.
- **Example**: `gtw:v1:war:1024:participants` -> `{555, 666, 777}`

## 4. User Scope

### Daily Free Attempt Tracking
Tracks if a user has used their daily free entry for a specific date (UTC).
- **Key**: `gtw:v1:user:{user_id}:free_entry:{YYYY-MM-DD}`
- **Type**: String (Value "1" if used)
- **TTL**: 24-48 hours (can expire after the date passes).
- **Example**: `gtw:v1:user:555:free_entry:2024-05-20` -> "1"

### User Entitlements Cache (Optional)
Cached list of active entitlements (passes, cosmetics).
- **Key**: `gtw:v1:user:{user_id}:entitlements`
- **Type**: Set (or Hash with expiry values)
- **TTL**: Short (~5-10 mins) or invalidated on update.
- **Example**: `gtw:v1:user:555:entitlements`

## 5. Rate Limits & Cooldowns

### Operation Cooldowns
Prevent spamming specific actions.
- **Key**: `gtw:v1:user:{user_id}:cooldown:{action}`
- **Type**: String
- **TTL**: matches cooldown duration.
- **Actions**: `join`, `submit`
- **Example**: `gtw:v1:user:555:cooldown:join`

### IP Rate Limits
Prevent abuse from specific IPs.
- **Key**: `gtw:v1:ip:{ip}:rate:{action}`
- **Type**: String (Counter) or fixed window.
- **TTL**: Window size (e.g., 1 minute).
- **Example**: `gtw:v1:ip:192.168.1.1:rate:join`

## 6. Atomicity & Lua Scripts

### War Join (Atomic)
**Scenario**: User tries to join a war using a free pass.
**Logic**:
1. Check if War exists and is open for joining.
2. Check if `gtw:v1:user:{id}:free_entry:{date}` exists.
3. If not exists:
   - SET `gtw:v1:user:{id}:free_entry:{date}` = 1
   - SADD `gtw:v1:war:{id}:participants` {id}
   - Return SUCCESS.
4. If exists: Return ERROR (Already used).
**Mechanism**: Lua Script.

### Score Submission (Atomic)
**Scenario**: User submits taps.
**Logic**:
1. Check if War is `active`.
2. Check if User is in `gtw:v1:war:{id}:participants`.
3. Validate `start_at` <= now <= `end_at` + grace_period.
4. ZINCRBY `gtw:v1:war:{id}:leaderboard` {taps} {id}
**Mechanism**: Lua Script (or MULTI/EXEC transaction).
