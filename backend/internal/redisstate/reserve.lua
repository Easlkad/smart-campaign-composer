-- KEYS[1]: the time at which the next place is free, in microseconds
-- ARGV[1]: the time that the wanted places take, in microseconds
-- Returns the time until the first wanted place. Only the clock of Redis is
-- used, so the clocks of the workers do not have to agree.
local clock = redis.call('TIME')
local now = clock[1] * 1000000 + clock[2]
local start = math.max(now, tonumber(redis.call('GET', KEYS[1]) or '0'))
local free = start + tonumber(ARGV[1])
redis.call('SET', KEYS[1], string.format('%.0f', free), 'PX', math.ceil((free - now) / 1000) + 1000)
return start - now
