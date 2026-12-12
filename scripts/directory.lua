local call, p, cutoff = redis.call, ARGV[1], tonumber(ARGV[2])
local rows = call('ZRANGE',p..'directory:posts',0,499,'WITHSCORES')
-- Normally the worker has already removed inactive communities. Enforce
-- the cutoff even between sweeps, without walking past the page limit.
if #call('ZRANGEBYSCORE',p..'directory','-inf',cutoff,'LIMIT',0,1) == 0 then
    return rows
end
local active = {}
for i=1,#rows,2 do
    if tonumber(call('ZSCORE',p..'directory',rows[i]) or 0) > cutoff then
        active[#active+1] = rows[i]
        active[#active+1] = rows[i+1]
    end
end
return active
