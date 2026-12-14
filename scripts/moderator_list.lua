-- Read the roster and its form version together. The Home page also
-- lists active site founders, separately from revocable local grants.
local call, p, sub = redis.call, ARGV[1], ARGV[2]
local founders = sub == '' and siteFounders(p) or {}
return {call('HGET',p..'mod-versions',sub) or 0,call('ZRANGE',p..'mods:'..sub,0,63),founders}
