-- KEYS[1]: the breaker of a channel
if redis.call('EXISTS', KEYS[1]) == 1 then
    redis.call('HSET', KEYS[1], 'probe_until', 0)
end
return 0
