-- Keep the site-wide Comments feed and index existing replies by community.
-- Publication sequences are unique. Save the cursor with each bounded batch.
local call, p = redis.call, ARGV[1]
local progress = p..'upgrade:community-comments'
local before = call('GET',progress) or '+inf'
if before == 'done' then return 'done' end
local rows = call('ZREVRANGEBYSCORE',p..'comments',before,'-inf','WITHSCORES','LIMIT',0,128)
for i=1,#rows,2 do
    local id = rows[i]
    local sub = call('HGET',p..'i:'..id,'sub')
    if sub and sub ~= '' then call('ZADD',p..'comments:'..sub,rows[i+1],id) end
end
local next = #rows == 256 and '('..rows[#rows] or 'done'
call('SET',progress,next)
return next
