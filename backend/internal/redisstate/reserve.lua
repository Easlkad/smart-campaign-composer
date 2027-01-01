-- KEYS[1]: the time at which the next place is free, in microseconds
-- ARGV[1]: the time that the wanted places take, in microseconds
-- ARGV[2]: the pause when nobody knows what was booked before, in microseconds
-- Returns the time until the first wanted place. Only the clock of Redis is
-- used, so the clocks of the workers do not have to agree.
local clock = redis.call('TIME')
local now = clock[1] * 1000000 + clock[2]
-- The key never expires, so it is only missing when Redis has lost its data.
local free = tonumber(redis.call('GET', KEYS[1]) or now + ARGV[2])
local start = math.max(now, free)
redis.call('SET', KEYS[1], string.format('%.0f', start + ARGV[1]))
return start - now
