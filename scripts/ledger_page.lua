-- A receipt sequence identifies the first row even if a new payment
-- arrived between pages. Read the head and slice in one Redis operation.
local p, name, first, limit = ARGV[1], ARGV[2], tonumber(ARGV[3]), tonumber(ARGV[4])
local head = tonumber(redis.call('HGET',p..'u:'..name,'tx') or 0)
local offset = 0
if first > 0 then offset = math.max(0,head-first) end
return {offset,redis.call('LRANGE',p..'transactions:'..name,offset,offset+limit)}
