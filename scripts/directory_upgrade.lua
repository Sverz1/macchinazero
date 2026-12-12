-- Backfill only active communities, newest activity first. No story bodies
-- or IDs are needed. Commit each batch before accepting the next one.
local call, p, cutoff = redis.call, ARGV[1], tonumber(ARGV[2])
local progress = p..'directory:posts:upgrade'
local start = call('GET',progress) or '0'
if start == 'done' then return start end
local rows = call('ZREVRANGE',p..'directory',start,tonumber(start)+31,'WITHSCORES')
local next = #rows == 64 and tostring(tonumber(start)+32) or 'done'
for i=1,#rows,2 do
    if tonumber(rows[i+1]) <= cutoff then
        next = 'done'
        break
    end
    local sub = rows[i]
    call('ZADD',p..'directory:posts',-call('ZCARD',p..'new:'..sub),sub)
end
call('SET',progress,next)
return next
