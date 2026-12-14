-- One position per comment, ordered by its own publication or its newest
-- incoming reply. Only signed comments have an owner to index. A person
-- replying to themselves gets a new row, never a duplicate in the old one.
local function trackComment(p,id,author,seq,parent,recipient)
    if author and redis.call('HEXISTS',p..'u:'..author,'created') == 1 then
        redis.call('ZADD',p..'activity:'..author,'GT',seq,id)
    end
    if recipient then
        redis.call('ZADD',p..'answers:'..parent,seq,id)
        redis.call('ZADD',p..'activity:'..recipient,'GT',seq,parent)
    end
end

-- Publishing and unhiding a comment use the same indexes. Restoring the
-- original sequence preserves chronology and the reader's subscription cutoff.
local function indexComment(p,id,root,parent,sub,author,seq,unread)
    local call = redis.call
    local function add(key) call('ZADD',p..key,seq,id) end
    call('HINCRBY',p..'i:'..root,'count',1)
    add(feedKey('comments',sub))
    if parent == root then add('responses:'..root) end
    local recipient = call('HGET',p..'i:'..parent,'author')
    local direct
    if recipient and recipient ~= author and call('HGET',p..'u:'..recipient,'created') then
        add('replies:'..recipient)
        if parent ~= root then
            direct = recipient
            add('direct:'..recipient)
            if unread then add('alerts:'..recipient) end
        end
    end
    trackComment(p,id,author,seq,parent,direct)
    invalidateItem(p,sub,root,false)
end

-- Remove a reply from public feeds and inboxes together, whether it was hidden,
-- erased by its author or removed with the surrounding discussion.
local function removeReply(p,sub,parent,id,hiding)
    local comments = p..feedKey('comments',sub)
    redis.call('ZREM',comments,id)
    local author = redis.call('HGET',p..'i:'..id,'author')
    -- Keep a placeholder while the member still has replies to read.
    if author and redis.call('ZCARD',p..'answers:'..id) == 0 then
        redis.call('ZREM',p..'activity:'..author,id)
    end
    if not parent then return end
    redis.call('ZREM',p..'responses:'..parent,id)
    local recipient = redis.call('HGET',p..'i:'..parent,'author')
    if not recipient then return end
    redis.call('ZREM',p..'replies:'..recipient,id)
    redis.call('ZREM',p..'direct:'..recipient,id)
    if redis.call('ZREM',p..'alerts:'..recipient,id) == 1 and hiding then
        redis.call('HSET',p..'i:'..id,'hidden_unread',1)
    end
    local answers = p..'answers:'..parent
    if redis.call('ZREM',answers,id) == 0 then return end
    local latest = redis.call('ZREVRANGE',answers,0,0,'WITHSCORES')[2]
    local seq = latest or redis.call('ZSCORE',comments,parent)
    if seq then
        -- Never recreate the index of a departing member during erasure.
        redis.call('ZADD',p..'activity:'..recipient,'XX',seq,parent)
    else
        redis.call('ZREM',p..'activity:'..recipient,parent)
    end
end
