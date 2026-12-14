-- The ordered list is permanent founding credit. Keep current authority
-- separate so that neither a resignation nor a new election rewrites it.
local function foundingTeam(p,sub)
    local call = redis.call
    for i,name in ipairs(call('LRANGE',p..'founders:'..sub,0,100)) do
        local account = p..'u:'..name
        if call('HEXISTS',account,'created') == 1 then
            call('ZADD',p..'team:'..sub,i,name)
            call('HSET',account,'mod:'..sub,'founder')
            call('ZREM',p..'mods:'..sub,name)
        end
    end
end
