local call, p, query = redis.call, ARGV[1], ARGV[2]
local key = p..'directory:names'
-- All names have equal scores. Seek to the first match, then jump by
-- rank so a deep page never walks the previous matches in BYLEX.
local first = call('ZRANGE',key,'['..query,'('..query..string.char(255),'BYLEX','LIMIT',0,1)[1]
if not first then return {} end
local start = call('ZRANK',key,first) + tonumber(ARGV[3])
local names = call('ZRANGE',key,start,start+tonumber(ARGV[4])-1)
local rows = {}
for _,name in ipairs(names) do
    if string.sub(name,1,#query) ~= query then break end
    rows[#rows+1] = name
    rows[#rows+1] = call('ZCARD',p..'new:'..name)
end
return rows
