-- Never return tallies, other members' participation or a third party's
-- nomination. Only the candidate and the electorate see the invitation.
local p,user,now = ARGV[1],ARGV[2],tonumber(ARGV[3])
local call,ballot = redis.call,p..'founder-election'
local function get(field) return call('HGET',ballot,field) end
local founder = siteAdmin(p..'u:'..user) and call('ZSCORE',p..'site-founders',user)
local expires = tonumber(get('expires') or 0)
local candidate = expires > now and get('candidate') or ''
local removal = candidate ~= '' and get('removal') == '1'
if not founder and (removal or user ~= candidate) then return {} end
return {siteFounders(p),call('GET',p..'founder-round') or '0',candidate,
        get('serial') or 0,expires,get('accepted') or 0,get('by') == user and 1 or 0,
        removal and 1 or 0}
