-- Read one page and its reply IDs together so new replies cannot change
-- the order between choosing the parents and fetching their children.
local p, name, before = ARGV[1], ARGV[2], ARGV[3]
local size, limit = tonumber(ARGV[4]), tonumber(ARGV[5])
local call = redis.call
local items = call('ZREVRANGEBYSCORE',p..'activity:'..name,before,'-inf','WITHSCORES','LIMIT',0,size+1)
-- Keep the IDs in display order for one batched load of all bodies.
local ids,counts = {},{}
for i=1,math.min(#items,2*size),2 do
    local id = items[i]
    local key = p..'answers:'..id
    counts[#counts+1] = call('ZCARD',key)
    ids[#ids+1] = id
    for _,reply in ipairs(call('ZREVRANGE',key,0,limit-1)) do
        ids[#ids+1] = reply
    end
end
local cursor = #items > 2*size and items[2*size] or '0'
return {cursor,ids,counts}
