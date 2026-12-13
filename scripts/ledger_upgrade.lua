-- Run without writers. Keep every original until all lists have been
-- verified. A failed batch can leave complete lists behind, so on retry
-- compare them with the source instead of appending the same rows again.
local call, p = redis.call, ARGV[1]
local progress = p..'upgrade:ledger'
local cursor = call('GET',progress) or 'copy:0'
-- Redis does not roll back a charge on a later ACL error. Exercise all
-- three new commands on a scratch list before allowing balance changes.
if cursor == 'copy:0' or cursor == 'done' then
    local probe = progress..':probe'
    call('DEL',probe)
    call('LPUSH',probe,'probe')
    call('LSET',probe,0,'ok')
    call('LTRIM',probe,1,0)
end
if cursor == 'done' then return cursor end
local phase, last = string.match(cursor,'^(%a+):(%d+)$')
assert(phase == 'copy' or phase == 'clean', 'invalid ledger upgrade cursor')

local function copy(name, old)
    local count = call('ZCARD',old)
    assert(count <= 100, 'unexpected legacy ledger size')
    if count == 0 then return end
    local key = p..'transactions:'..name
    local tx = tonumber(call('HGET',p..'u:'..name,'tx'))
    local rows = call('ZREVRANGE',old,0,-1)
    for i,row in ipairs(rows) do
        assert(tonumber(string.match(row,'^(%d+):')) == tx-i+1, 'invalid ledger sequence')
    end
    if call('EXISTS',key) == 0 then call('RPUSH',key,unpack(rows)) end
    local saved = call('LRANGE',key,0,count)
    assert(#saved == count, 'ledger length mismatch')
    for i,row in ipairs(rows) do assert(saved[i] == row, 'ledger entry mismatch') end
end

local members = call('ZRANGEBYSCORE',p..'members','('..last,'+inf','WITHSCORES','LIMIT',0,8)
for i=1,#members,2 do
    local name = members[i]
    local old = p..'ledger:'..name
    if phase == 'copy' then copy(name,old) else call('DEL',old) end
end
if #members == 16 then
    cursor = phase..':'..members[#members]
elseif phase == 'copy' then
    cursor = 'clean:0'
else
    cursor = 'done'
end
call('SET',progress,cursor)
return cursor
