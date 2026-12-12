-- Read the roster and its form version together. The Home page also
-- lists active site founders, separately from revocable local grants.
local call, p, sub = redis.call, ARGV[1], ARGV[2]
local founders = {}
if sub == '' then
    for _,name in ipairs(call('ZRANGE',p..'site-founders',0,63)) do
        if siteAdmin(p..'u:'..name) then founders[#founders+1] = name end
    end
end
return {call('HGET',p..'mod-versions',sub) or 0,call('ZRANGE',p..'mods:'..sub,0,63),founders}
