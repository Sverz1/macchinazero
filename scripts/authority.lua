-- The original operator flag is effective only on site founders.
-- Community appointments never touch either of these fields.
local function siteAdmin(account)
    return redis.call('HGET',account,'mod') == '1'
       and redis.call('HGET',account,'founder') == '1'
end

local function moderates(account,sub)
    return siteAdmin(account) or (sub and redis.call('HEXISTS',account,'mod:'..sub) == 1)
end

-- Only active, indexed site administrators form the electorate. A Home
-- appointment or a community's founding credit confers no site vote.
local function siteFounders(p)
    local names = {}
    for _,name in ipairs(redis.call('ZRANGE',p..'site-founders',0,63)) do
        if siteAdmin(p..'u:'..name) then names[#names+1] = name end
    end
    return names
end
