-- Second pass only for members with invitations or open ballots. Recheck
-- the viewer's role and round before returning any private notice.
local p,user,now = ARGV[1],ARGV[2],tonumber(ARGV[3])
local call,rows = redis.call,{}
for i=4,#ARGV,3 do
    local kind,sub,proof = ARGV[i],ARGV[i+1],ARGV[i+2]
    if kind == 'admin' then
        local signature,team = teamSignature(p,sub)
        if includes(team,user) then
            local active = adminBallots(p,sub,now,signature)
            for _,entry in pairs(active) do
                if not entry.votes[approvalMarker(proof,entry.round)] then
                    rows[#rows+1] = {sub,kind}
                    break
                end
            end
        end
    else
        local ballot,sequence = electionKeys(p,sub)
        local fields = call('HMGET',ballot,'candidate','expires','removal','accepted')
        if tonumber(fields[2] or 0) > now then
            if kind == 'invite' then
                if fields[1] == user and fields[3] ~= '1' and not fields[4] then
                    rows[#rows+1] = {sub,kind}
                end
            elseif call('GET',sequence) == kind and call('HEXISTS',ballot,proof) == 0
                and includes(electorate(p,sub),user) then
                rows[#rows+1] = {sub,fields[1] == user and 'subject' or 'vote'}
            end
        end
    end
end
return rows
