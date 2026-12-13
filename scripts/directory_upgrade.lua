-- Older directories included empty communities and could count the date
-- of a deleted story. Page over subs, which stays stable as we rebuild.
local call, p, cutoff = redis.call, ARGV[1], tonumber(ARGV[2])
local progress = p..'directory:weekly:upgrade'
local start = call('GET',progress) or '0'
if start == 'done' then return start end
local rows = call('ZRANGE',p..'subs',start,tonumber(start)+31)
for _,sub in ipairs(rows) do updateDirectory(p,sub,cutoff) end
local next = #rows == 32 and tostring(tonumber(start)+32) or 'done'
call('SET',progress,next)
return next
