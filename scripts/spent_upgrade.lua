-- Run once before serving traffic. Each batch commits its own cursor.
-- Rebuild from receipts first, then fill gaps from surviving records.
local call, p = redis.call, ARGV[1]
local progress = p..'spent:upgrade'
local phase = call('HGET',progress,'phase') or 'members'
if phase == 'done' then return phase end
local offset = tonumber(call('HGET',progress,'offset') or 0)

local function advance(next, cursor)
    call('HSET',progress,'phase',next,'offset',cursor)
    return 'more'
end

-- Accounts created after the ledger began can have a complete history
-- even without a welcome gift. An older receipt proves it was running.
local since = tonumber(call('HGET',progress,'since'))
local function receipts(name)
    local account = p..'u:'..name
    local created = tonumber(call('HGET',account,'created'))
    if not created or call('HEXISTS',account,'spent') == 1 then return end
    local rows = call('LRANGE',p..'transactions:'..name,0,ledgerLimit-1)
    local spent, votes = 0, {}
    local complete = since and created > since and #rows == tonumber(call('HGET',account,'tx') or 0)
    -- Process pending votes before their refunds, oldest first.
    for i=#rows,1,-1 do
        local row = rows[i]
        local seq, stamp, amount, reason, ref = string.match(row,'^(%d+):(%d+):([%-0-9]+):%d+:([a-z]+):(.*)$')
        since = math.min(since or math.huge,tonumber(stamp))
        if seq == '1' and (reason == 'welcome' or reason == 'founder') then complete = true end
        if reason == 'up' or reason == 'down' then
            votes[ref] = -tonumber(amount)
        elseif reason == 'undo' or reason == 'refund' then
            votes[ref] = nil
        else
            spent = spent + spentAmount(tonumber(amount),reason)
        end
    end
    for id,cost in pairs(votes) do
        -- Still reversible. The normal settlement worker will count it.
        if not call('ZSCORE',p..'due',id..':'..name) then spent = spent + cost end
    end
    call('HSET',account,'spent',spent)
    if not complete then call('HSET',account,'spent_partial',1) end
end

if phase == 'members' then
    local rows = call('ZRANGEBYSCORE',p..'members','('..offset,'+inf','WITHSCORES','LIMIT',0,8)
    for i=1,#rows,2 do receipts(rows[i]) end
    if since then call('HSET',progress,'since',since) end
    if #rows == 16 then return advance('members',rows[#rows]) end
    return advance('subs',0)
end

-- Match receipts by action and reference. Timestamps alone cannot
-- distinguish events on either side of the 100-row cut in the same second.
local function recover(name, stamp, reason, ref, amount)
    local account = p..'u:'..name
    if not call('HGET',account,'spent_partial') then return end
    if stamp < tonumber(call('HGET',account,'created')) then return end
    for _,row in ipairs(call('LRANGE',p..'transactions:'..name,0,ledgerLimit-1)) do
        local kind, id = string.match(row,':([a-z]+):([^:]*)$')
        if reason == kind and ref == id then return end
    end
    call('HINCRBY',account,'spent',amount)
end

if phase == 'subs' then
    local rows = call('ZRANGE',p..'subs',offset,offset+3,'WITHSCORES')
    for i=1,#rows,2 do
        local sub = rows[i]
        for _,name in ipairs(call('LRANGE',p..'founders:'..sub,0,100)) do
            recover(name,tonumber(rows[i+1]),'opened',sub,foundingCost)
        end
    end
    if #rows == 8 then return advance('subs',offset+4) end
    return advance('items',0)
end

-- Old vote hashes expire. A removed item can still have vote records
-- even after a refund. Use only visible votes with an unambiguous cost.
-- Bound HGETALL by the number of accounts ever issued on small sites.
local small = tonumber(call('GET',p..'member-seq') or 0) <= 4096
local last = tonumber(call('GET',p..'seq') or 0)
local budget = 128
for n=offset+1,math.min(last,offset+64) do
    local id, item = tostring(n), p..'i:'..n
    local author, root = call('HGET',item,'author'), call('HGET',item,'root')
    if author and root and call('HGET',item,'seq') then
        local story = root == id
        recover(author,tonumber(call('HGET',item,'time')),story and 'story' or 'comment',id,story and 4 or 1)
        if small and call('HGET',item,'status') == 'live' and call('HGET',p..'i:'..root,'status') == 'live' then
            local rows = call('HGETALL',item..':votes')
            for i=1,#rows,2 do
                local kind, stamp, cost, state = string.match(rows[i+1],'^(%a+):(%d+):?(%d*):?(%a*)$')
                if state == 'settled' or state == '' then
                    recover(rows[i],tonumber(stamp),kind,id,tonumber(cost) or 2)
                end
            end
            budget = budget - #rows/2
        end
    end
    offset = n
    if budget <= 0 then break end
end
if offset < last then return advance('items',offset) end
call('HDEL',progress,'offset','since')
call('HSET',progress,'phase','done')
return 'done'
