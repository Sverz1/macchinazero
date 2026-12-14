-- Admin approvals belong to one precise electorate. Recheck membership
-- even before the asynchronous cleanup of a retired account reaches us.
local function teamSignature(p,sub)
    local team = electorate(p,sub)
    table.sort(team)
    return table.concat(team,','),team
end

-- The server supplies a keyed pseudonym for the member in this scope.
-- Salt it with the version at opening, unique even for a repeat proposal.
-- No marker from an earlier round can be counted or compared directly.
local function approvalMarker(seed,round)
    return redis.sha1hex(seed..':'..round)
end

local function approvals(entry)
    local count = 0
    for _ in pairs(entry.votes) do count = count+1 end
    return count
end

-- At most sixteen proposals per community. Dismissal of an existing local
-- grant stays possible if its holder later becomes a Home founder.
local function adminBallots(p,sub,now,roster,prune)
    local call,key = redis.call,p..'ballots:'..sub
    local rows = call('HGETALL',key)
    local active,count = {},0
    for i=1,#rows,2 do
        local name,entry = rows[i],cjson.decode(rows[i+1])
        local target = p..'u:'..name
        if entry.expires <= now or entry.roster ~= roster or not call('HGET',target,'created')
            or (siteAdmin(target) and not entry.removal) or (call('HEXISTS',target,'mod:'..sub) == 1) ~= entry.removal then
            if prune then call('HDEL',key,name) end
        else
            active[name] = entry
            count = count+1
        end
    end
    return active,count
end
