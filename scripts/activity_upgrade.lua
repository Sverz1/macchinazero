-- Cover every community, including those absent from the directory.
-- Allocation and publication can occur in different orders, so trackComment
-- only advances activity. Replaying a batch never changes read receipts.
local call, p = redis.call, ARGV[1]
local progress = p..'upgrade:comment-activity'
local cursor = call('GET',progress) or '0'
if cursor == 'done' then return cursor end
local last = tonumber(call('GET',p..'seq') or 0)
local stop = math.min(tonumber(cursor)+128,last)
for n=tonumber(cursor)+1,stop do
    local id = tostring(n)
    local item = p..'i:'..id
    local root = call('HGET',item,'root')
    if root and root ~= id then
        local sub = call('HGET',item,'sub')
        local seq = call('ZSCORE',p..feedKey('comments',sub),id)
        if seq then
            local parent = call('HGET',item,'parent')
            local recipient = parent and parent ~= root and call('HGET',p..'i:'..parent,'author')
            if recipient and not call('ZSCORE',p..'replies:'..recipient,id) then recipient = nil end
            trackComment(p,id,call('HGET',item,'author'),seq,parent,recipient)
        end
    end
end
cursor = stop == last and 'done' or tostring(stop)
call('SET',progress,cursor)
return cursor
