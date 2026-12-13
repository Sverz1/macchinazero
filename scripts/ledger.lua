-- Only final charges count as public spending. A vote settles separately,
-- and a proposal spends its hold only when the community opens.
local foundingCost = 8
local function spentAmount(amount, reason)
    -- A visible 12-point jump could identify an anonymous poster.
    if reason == 'anonymous' or reason == 'pass' then return 0 end
    if reason == 'opened' then return foundingCost end
    if amount >= 0 or reason == 'up' or reason == 'down'
        or reason == 'propose' or reason == 'back' then return 0 end
    return -amount
end

-- Change the spendable balance and record its actual value in one script.
-- The per-account sequence distinguishes identical events in the same second.
-- References are IDs, public names or empty. Never store text, keys or passes.
local function change(p, now, user, amount, reason, ref)
    local call = redis.call
    local account, history = p..'u:'..user, p..'transactions:'..user
    local balance = call('HINCRBY',account,'balance',amount)
    local spent = spentAmount(amount,reason)
    if spent > 0 then call('HINCRBY',account,'spent',spent) end
    local seq = call('HINCRBY',account,'tx',1)
    local row = table.concat({seq,now,amount,balance,reason,ref or ''},':')
    call('LPUSH',history,row)
    call('LTRIM',history,0,ledgerLimit-1)
    return balance
end
