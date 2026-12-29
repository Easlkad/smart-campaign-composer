-- KEYS[1]: the breaker of a channel, missing while everything is fine
-- ARGV[1]: how long a probe may take, in milliseconds
-- Returns the time to wait and whether only a single probe is allowed.
local clock = redis.call('TIME')
local now = clock[1] * 1000 + math.floor(clock[2] / 1000)
local state = redis.call('HMGET', KEYS[1], 'trips', 'open_until', 'probe_until')
local trips = tonumber(state[1] or 0)
local open_until = tonumber(state[2] or 0)
local probe_until = tonumber(state[3] or 0)

if trips == 0 then return {0, 0} end
if now < open_until then return {open_until - now, 0} end
if now < probe_until then return {math.min(probe_until - now, 200), 0} end
redis.call('HSET', KEYS[1], 'probe_until', now + ARGV[1])
return {0, 1}
