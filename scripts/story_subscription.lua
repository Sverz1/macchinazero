-- Store a private publication boundary. Replaying a subscribe request
-- must not move it forward and hide comments already received.
local p, op, now, name, id = ARGV[1], ARGV[2], tonumber(ARGV[3]), ARGV[4], ARGV[5]
local call, item, key = redis.call, p..'i:'..id, p..'subscriptions:'..name
if not call('HGET',p..'u:'..name,'created') then return '!Sign in first.' end
if op == 'unsubscribe' then
    -- Allow cleanup even if the story has since disappeared.
    call('ZREM',key,id)
    return 'ok'
end
if op ~= 'subscribe' or call('HGET',item,'root') ~= id or call('HGET',item,'status') ~= 'live' then
    return '!Choose a live story.'
end
if call('HGET',item,'author') == name then return '!You already receive replies to your stories.' end
if now - tonumber(call('HGET',item,'time')) >= 1209600
    and call('HGET',p..'pins',feedKey('top',call('HGET',item,'sub'))) ~= id then
    return '!This discussion is closed.'
end
call('ZADD',key,'NX',call('GET',p..'published'),id)
return 'ok'
