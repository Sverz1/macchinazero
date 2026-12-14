-- One private, short-lived ballot. Only the maintenance worker calls the
-- script without an actor. It cannot settle an election before its deadline.
local p, op, now, user, key, name, serial, round, marker = unpack(ARGV)
local call = redis.call
local ballot, sequence, index = p..'founder-election', p..'founder-round', p..'site-founders'
local function get(field) return call('HGET',ballot,field) end
local function close(result)
    call('DEL',ballot)
    return result
end
local function founder(who)
    return call('ZSCORE',index,who) and siteAdmin(p..'u:'..who)
end

now = tonumber(now)
local expires = tonumber(get('expires') or 0)
local due = op == 'finish' and #ARGV == 3
local opening = op == 'nominate' or op == 'remove'
local removal = get('removal') == '1'
if due then
    if expires == 0 or now < expires then return 'idle' end
    name,serial = get('candidate'),get('serial')
else
    if call('HGET',p..'u:'..user,'key') ~= key then return '!Your access key changed. Sign in again.' end
    if op == 'accept' or op == 'decline' then
        if user ~= name or removal then return '!Only a nominee can respond.' end
    elseif not founder(user) then
        return '!Only current site founders can do that.'
    end
    if (call('GET',sequence) or '0') ~= round then return '!Reload the founders page before continuing.' end
    if op == 'resign' then
        if user ~= name then return '!You can only resign your own role.' end
    elseif opening then
        if expires > 0 then return '!A founder vote is already open.' end
        if name == user then return '!Choose another member.' end
        removal = op == 'remove'
    elseif expires <= now or get('candidate') ~= name or get('serial') ~= serial then
        return '!This vote is closed.'
    elseif removal and user == name then
        return '!You cannot vote on your own removal.'
    end
end

local roster, target = siteFounders(p), p..'u:'..name
table.sort(roster)
local count = #roster
if call('HGET',target,'serial') ~= serial or not call('HGET',target,'created') then
    if due then return close('closed') end
    return '!The member changed. Reload the founders page.'
end

-- Change authority and invalidate every prior session in the same commit.
-- A demotion preserves the account, balance and independent community roles.
local function changeRole(result)
    revokeSessions(p,name)
    if result == 'elected' then
        call('HSET',target,'mod',1,'founder',1)
        call('ZADD',index,now,name)
        call('HDEL',target,'mod:')
        call('ZREM',p..'mods:',name)
    else
        call('HDEL',target,'mod','founder')
        call('ZREM',index,name)
        call('DEL',p..'backup:chat:'..name)
    end
    call('HINCRBY',p..'mod-versions','',1)
    logDecision(p,'',now,name,result,0)
    call('INCR',p..'revision')
    return close(result)
end

-- Resignation is independent of voting. A changed electorate invalidates
-- any pending tally and any outstanding forms, including other resignations.
if op == 'resign' then
    if count < 2 then return '!Appoint another founder before stepping down.' end
    call('INCR',sequence)
    return changeRole('resigned')
end
if removal then
    if count < 3 or not founder(name) then
        return close('!Removal requires at least three current founders.')
    end
elseif count == 0 or call('ZCARD',index) >= founderLimit then
    return close('!The founder list cannot be extended.')
elseif call('HGET',target,'founder') == '1' or call('ZSCORE',index,name) then
    return close('!Choose a current member who is not a site founder.')
end

if opening then
    local week = 7*86400
    call('INCR',sequence)
    call('HSET',ballot,'candidate',name,'serial',serial,'by',user,'expires',now+week,
         'roster',table.concat(roster,','),'removal',removal and 1 or 0,'yes',0,'no',0)
    -- Only a sole founder's nomination is itself an approval. As soon as
    -- a second founder joins, nomination and voting are separate again.
    if count == 1 then call('HSET',ballot,marker,1,'yes',1) end
    -- Allow the worker to catch up after downtime. Never accept a late vote.
    call('EXPIRE',ballot,week+86400)
    return 'open'
end
if get('roster') ~= table.concat(roster,',') then
    return close('!The founders changed. Start a new vote.')
end
if not due then
    if op == 'decline' or (op == 'cancel' and get('by') == user) then
        return close('closed')
    elseif op == 'accept' then
        call('HSET',ballot,'accepted',1)
    elseif op == 'yes' or op == 'no' then
        -- The marker signals participation only. No individual choice,
        -- order or vote timestamp is stored alongside it.
        if count == 1 or get(marker) then return '!You already voted.' end
        call('HSET',ballot,marker,1)
        call('HINCRBY',ballot,op,1)
    else
        return '!Invalid founder action.'
    end
end

-- Waiting for every eligible response (or the deadline) avoids exposing
-- when the deciding vote arrived. Abstentions never shrink the denominator.
local eligible = removal and count-1 or count
local yes = tonumber(get('yes'))
local consent = removal or get('accepted')
if not due and (not consent or yes+tonumber(get('no')) < eligible) then return 'open' end
if not consent or 3*yes < 2*eligible then return close('closed') end
return changeRole(removal and 'removed' or 'elected')
