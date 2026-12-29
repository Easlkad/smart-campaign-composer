-- KEYS[1]: the breaker of a channel
-- ARGV: healthy (1 or 0), the provider's Retry-After, failures that stop the
--       channel, first pause, longest pause. Times are in milliseconds.
-- Returns the pause when this report has stopped the channel, otherwise 0.
local clock = redis.call('TIME')
local now = clock[1] * 1000 + math.floor(clock[2] / 1000)
local state = redis.call('HMGET', KEYS[1], 'failures', 'trips', 'open_until')
local failures = tonumber(state[1] or 0)
local trips = tonumber(state[2] or 0)
local open_until = tonumber(state[3] or 0)

-- These answers belong to messages that were on their way before the stop.
if now < open_until then return 0 end

if ARGV[1] == '1' then
    redis.call('DEL', KEYS[1])
    return 0
end

failures = failures + 1
if trips == 0 and failures < tonumber(ARGV[3]) then
    redis.call('HSET', KEYS[1], 'failures', failures)
    redis.call('PEXPIRE', KEYS[1], 60000)
    return 0
end

local pause = math.min(tonumber(ARGV[4]) * 2 ^ trips, tonumber(ARGV[5]))
pause = math.max(pause, tonumber(ARGV[2]))
redis.call('HSET', KEYS[1], 'failures', 0, 'trips', trips + 1, 'open_until', now + pause, 'probe_until', 0)
redis.call('PEXPIRE', KEYS[1], pause + 3600000)
return pause
