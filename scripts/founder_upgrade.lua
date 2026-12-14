-- Run once before serving traffic. An empty team after account erasure
-- must never be repopulated from historical credits on a later restart.
local p,call = ARGV[1],redis.call
local key = p..'team:upgrade:v1'
local offset = call('GET',key) or '0'
if offset == 'done' then return offset end
local subs = call('ZRANGE',p..'subs',offset,tonumber(offset)+7)
for _,sub in ipairs(subs) do
    if call('LLEN',p..'founders:'..sub) > founderLimit then
        return '!Review oversized founding team for /'..sub..'.'
    end
    foundingTeam(p,sub)
    -- Old named two-vote nominations cannot authorize a majority decision.
    call('DEL',p..'ballots:'..sub)
    call('HINCRBY',p..'mod-versions',sub,1)
end
local next = #subs == 8 and tostring(tonumber(offset)+8) or 'done'
call('SET',key,next)
if next == 'done' then
    local old = p..'founder-election'
    local expires = call('HGET',old,'expires')
    if expires then
        call('ZADD',p..'founder-due',expires,'')
        if call('HGET',old,'removal') ~= '1' then
            local invites = p..'founder-invites:'..call('HGET',old,'candidate')
            call('ZADD',invites,expires,'')
            call('EXPIRE',invites,8*86400)
        end
    end
    call('INCR',p..'revision')
end
return next
