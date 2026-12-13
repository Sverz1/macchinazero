-- Keep the original marker so a directory rebuild never changes votes.
local call, p = redis.call, ARGV[1]
local progress = p..'directory:upgrade'
local start = call('GET',progress) or '0'
if start == 'done' then return start end

-- Move outstanding three-person proposals to the new default. Leave
-- custom targets alone. Require a reload before spending on changed terms.
if start == '0' and ARGV[2] == '9' then
    for _,sub in ipairs(call('ZRANGE',p..'proposals',0,99)) do
        if call('HGET',p..'quorum',sub) == '2' then
            call('HSET',p..'quorum',sub,9)
            call('HSET',p..'proposal-versions',sub,call('INCR',p..'proposal-seq'))
        end
    end
end

call('SET',progress,'done')
return 'done'
