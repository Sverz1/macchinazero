-- Read a single community or the bounded proposals directory in one
-- snapshot. Cancellation or the last vote cannot split these reads.
local p, sub, cutoff = ARGV[1], ARGV[2], tonumber(ARGV[3])
local call = redis.call
local pending = p..'proposals'
local names = {sub}
if sub == '' then
    names = call('ZREVRANGE',p..'proposal-votes',0,99)
end
local rows = {}
for _,name in ipairs(names) do
    local opened = call('ZSCORE',p..'subs',name) or 0
    local started = tonumber(call('ZSCORE',pending,name) or 0)
    if opened ~= 0 or started > cutoff then
        local founders = call('LRANGE',p..'founders:'..name,0,100)
        local avatars, originals = {}, {}
        local description = ''
        if opened ~= 0 then
            originals = founders
            founders = electorate(p,name)
            description = call('HGET',p..'descriptions',name) or ''
        end
        -- Only individual community pages display avatars.
        if sub ~= '' then
            for i,member in ipairs(founders) do
                avatars[i] = call('HGET',p..'u:'..member,'avatar') or ''
            end
        end
        rows[#rows+1] = {name,opened,started,call('HGET',p..'quorum',name) or 0,
            call('HGET',p..'proposal-versions',name) or 0,
            founders,avatars,description,originals}
    end
end
return rows
