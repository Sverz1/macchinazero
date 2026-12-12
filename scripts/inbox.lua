-- Remove a reply from public feeds and inboxes together, whether it was hidden,
-- erased by its author or removed with the surrounding discussion.
local function removeReply(p,sub,parent,id)
    redis.call('ZREM',p..'comments',id)
    if sub and sub ~= '' then redis.call('ZREM',p..'comments:'..sub,id) end
    if not parent then return end
    local recipient = redis.call('HGET',p..'i:'..parent,'author')
    if not recipient then return end
    redis.call('ZREM',p..'replies:'..recipient,id)
    redis.call('ZREM',p..'direct:'..recipient,id)
    redis.call('ZREM',p..'alerts:'..recipient,id)
end
