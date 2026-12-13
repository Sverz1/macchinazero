-- Recount public contributions once, before serving traffic. The author
-- index can still contain replies to discussions removed by a moderator.
-- Keep those references intact and check membership in the Comments feed.
local call, p = redis.call, ARGV[1]
local progress = p..'upgrade:profile-counts'
local cursor = call('GET',progress) or '0:0'
if cursor == 'done' then return cursor end
local last, offset = string.match(cursor,'^(%d+):(%d+)$')
offset = tonumber(offset)
local members = call('ZRANGEBYSCORE',p..'members','('..last,'+inf','WITHSCORES','LIMIT',0,32)
local budget = 128
for i=1,#members,2 do
    local name = members[i]
    local account = p..'u:'..name
    local ids = call('ZRANGE',p..'by:'..name,offset,offset+budget-1)
    local total, stories = 0, 0
    for _,id in ipairs(ids) do
        if call('HGET',p..'i:'..id,'root') == id then
            total, stories = total+1, stories+1
        elseif call('ZSCORE',p..feedKey('comments',call('HGET',p..'i:'..id,'sub')),id) then
            total = total+1
        end
    end
    if offset == 0 then
        if #ids > 0 then call('HSET',account,'accepted',total,'stories',stories) end
    elseif #ids > 0 then
        call('HINCRBY',account,'accepted',total)
        call('HINCRBY',account,'stories',stories)
    end
    budget = budget - #ids
    if budget == 0 then
        cursor = last..':'..(offset+#ids)
        call('SET',progress,cursor)
        return cursor
    end
    last, offset = members[i+1], 0
end
cursor = #members == 64 and last..':0' or 'done'
call('SET',progress,cursor)
return cursor
