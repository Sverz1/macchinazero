local call, p, query = redis.call, ARGV[1], ARGV[2]
-- All names have equal scores, so a prefix is a single alphabetical range.
local names = call('ZRANGE',p..'directory:names','['..query,'('..query..string.char(255),
                   'BYLEX','LIMIT',ARGV[3],ARGV[4])
local rows = {}
for _,name in ipairs(names) do
    rows[#rows+1] = name
    rows[#rows+1] = call('ZCARD',p..'new:'..name)
end
return rows
