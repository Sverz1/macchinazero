-- A device occupies one index slot, including during a cookie handoff.
-- Revoke its unacknowledged predecessor along with the active token.
local function dropSession(p,id)
    local prefix = p..'session:'
    local record = redis.call('GET',prefix..id)
    local previous = record and string.match(record,'|(%x+)$')
    if previous then redis.call('DEL',prefix..previous) end
    redis.call('DEL',prefix..id)
end

local function revokeSessions(p,name)
    local key = p..'sessions:'..name
    for _,id in ipairs(redis.call('ZRANGE',key,0,-1)) do dropSession(p,id) end
    redis.call('DEL',key)
end

-- Home keeps the original keys, including any vote open at upgrade.
-- The empty scope is distinct from a community literally named /home.
local function electionKeys(p,sub)
    local suffix = sub == '' and '' or ':'..sub
    return p..'founder-election'..suffix, p..'founder-round'..suffix
end

local function closeElection(p,sub)
    local ballot = electionKeys(p,sub)
    local name = redis.call('HGET',ballot,'candidate')
    if name then redis.call('ZREM',p..'founder-invites:'..name,sub) end
    redis.call('ZREM',p..'founder-due',sub)
    redis.call('DEL',ballot)
end

-- Only additions create invitations. Changing keys must not stop a removal.
local function cancelInvitation(p,name)
    local key = p..'founder-invites:'..name
    for _,sub in ipairs(redis.call('ZRANGE',key,0,20)) do
        local ballot = electionKeys(p,sub)
        if redis.call('HGET',ballot,'candidate') == name and redis.call('HGET',ballot,'removal') ~= '1' then
            closeElection(p,sub)
        end
    end
    redis.call('DEL',key)
end
