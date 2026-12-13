-- Partition the old site-wide feed, leaving only Home in "comments".
-- A fresh cursor also upgrades sites that already copied community entries.
-- Publication sequences are unique and stable as we remove each batch.
local call, p = redis.call, ARGV[1]
local progress = p..'upgrade:scoped-comments'
local before = call('GET',progress) or '+inf'
if before == 'done' then return 'done' end
local rows = call('ZREVRANGEBYSCORE',p..'comments',before,'-inf','WITHSCORES','LIMIT',0,128)
for i=1,#rows,2 do
    local id = rows[i]
    local sub = call('HGET',p..'i:'..id,'sub')
    if sub and sub ~= '' then
        call('ZADD',p..'comments:'..sub,rows[i+1],id)
        call('ZREM',p..'comments',id)
    end
end
local next = #rows == 256 and '('..rows[#rows] or 'done'
if next == 'done' then call('INCR',p..'revision') end
call('SET',progress,next)
return next
