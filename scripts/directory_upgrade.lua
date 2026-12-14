-- Rebuild the name and activity indexes from all open communities, even
-- on installations that already completed the weekly directory upgrade.
local call, p, cutoff = redis.call, ARGV[1], tonumber(ARGV[2])
local progress = p..'directory:names:upgrade'
local start = call('GET',progress) or '0'
if start == 'done' then return start end
local rows = call('ZRANGE',p..'subs',start,tonumber(start)+31)
for _,sub in ipairs(rows) do
    call('ZADD',p..'directory:names',0,sub)
    updateDirectory(p,sub,cutoff)
end
local next = #rows == 32 and tostring(tonumber(start)+32) or 'done'
call('SET',progress,next)
return next
