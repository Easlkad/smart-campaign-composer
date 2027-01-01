-- KEYS[1]: the time at which the next place is free, in microseconds
-- ARGV[1]: the time that the wanted places take, in microseconds
-- ARGV[2]: the pause when nobody knows what was booked before, in microseconds
-- ARGV[3]: how far ahead the last wanted place may end, in microseconds
-- Returns 1 and the time until the first wanted place, or 0 and the time until
-- it makes sense to ask again. Only the clock of Redis is used, so the clocks
-- of the workers do not have to agree.
local clock = redis.call('TIME')
local now = clock[1] * 1000000 + clock[2]
local free = tonumber(redis.call('GET', KEYS[1]))
if not free then
    -- The key never expires, so it is only missing when Redis has lost its data.
    free = now + ARGV[2]
    redis.call('SET', KEYS[1], string.format('%.0f', free))
end
local start = math.max(now, free)
local too_far = start + ARGV[1] - now - ARGV[3]
if too_far > 0 then
    return {0, too_far}
end
redis.call('SET', KEYS[1], string.format('%.0f', start + ARGV[1]))
return {1, start - now}
