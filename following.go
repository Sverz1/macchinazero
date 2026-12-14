package main

import (
	"sort"

	"github.com/gomodule/redigo/redis"
)

// Fetch the header controls together. Following has already read its
// subscriptions to build the feed, so keep that same snapshot for its menu.
func (p *page) navigation() error {
	c := p.primary.Get()
	defer c.Close()
	fields := []any{&p.UnreadReplies}
	if err := c.Send("ZCARD", p.prefix+"alerts:"+p.viewer()); err != nil {
		return err
	}
	var candidate, round string
	if err := c.Send("HGET", p.prefix+"founder-election", "candidate"); err != nil {
		return err
	}
	fields = append(fields, &candidate)
	if p.Followed == nil {
		if err := c.Send("SMEMBERS", p.prefix+"following:"+p.viewer()); err != nil {
			return err
		}
		fields = append(fields, &p.Followed)
	}
	// The global queue already includes every community. Local moderators
	// only get counts from their own queues, including "check:" for Home.
	if p.User.Mod {
		if err := c.Send("GET", p.prefix+"founder-round"); err != nil {
			return err
		}
		fields = append(fields, &round)
		if err := c.Send("ZCARD", p.prefix+"check"); err != nil {
			return err
		}
		fields = append(fields, &p.PendingReviews)
	} else {
		for _, sub := range p.User.Moderates {
			if err := c.Send("ZCARD", p.prefix+"check:"+sub); err != nil {
				return err
			}
		}
	}
	values, err := redis.Values(c.Do(""))
	if err != nil {
		return err
	}
	queues, err := redis.Scan(values, fields...)
	if err != nil {
		return err
	}
	sort.Strings(p.Followed)
	// Keep the Account link after responding, but retire the reminder.
	// Only participants in an open election need this extra lookup.
	p.FounderInvite = candidate == p.viewer()
	if p.View != "founders" && candidate != "" && (p.User.Mod || p.FounderInvite) {
		field := "accepted"
		if p.User.Mod {
			field = p.founderMarker(round)
		}
		responded, err := redis.Bool(c.Do("HEXISTS", p.prefix+"founder-election", field))
		if err != nil {
			return err
		}
		p.FounderNotice = !responded
	}
	p.ReviewURL = "/review"
	for i, reply := range queues {
		n, err := redis.Int(reply, nil)
		if err != nil {
			return err
		}
		if n == 0 {
			continue
		}
		sub := p.User.Moderates[i]
		if p.ReviewCounts == nil {
			p.ReviewCounts = make(map[string]int)
			p.ReviewURL = "/review?sub=" + sub
		}
		p.ReviewCounts[sub] = n
		p.PendingReviews += n
	}
	return nil
}

func (p *page) subscriptions() error {
	names, err := redis.Strings(p.do("SMEMBERS", p.prefix+"following:"+p.viewer()))
	if err != nil {
		return err
	}
	sort.Strings(names)
	p.Followed = names
	return nil
}

func (p *page) Follows(name string) bool {
	i := sort.SearchStrings(p.Followed, name)
	return i < len(p.Followed) && p.Followed[i] == name
}

// Merge bounded slices, never entire sorted sets. Publication sequence is
// unique across communities, so the last score makes a stable, cheap cursor.
func (p *page) following() error {
	if len(p.Followed) == 0 {
		return nil
	}
	max := "+inf"
	if raw := p.r.URL.Query().Get("before"); raw != "" {
		n, err := parseID(raw)
		if err != nil {
			return err
		}
		max = "(" + num(n)
	}
	ids, err := p.followingIDs(max)
	if err != nil {
		return err
	}
	p.Items, err = p.items(ids, p.viewer())
	p.Items = liveItems(p.Items)
	return err
}

// Release the pipeline connection before loading the stories.
func (p *page) followingIDs(max string) ([]int64, error) {
	c := p.primary.Get()
	defer c.Close()
	for _, sub := range p.Followed {
		err := c.Send("ZREVRANGEBYSCORE", p.prefix+"new:"+sub, max, "-inf", "WITHSCORES", "LIMIT", 0, feedSize+1)
		if err != nil {
			return nil, err
		}
	}
	if err := c.Flush(); err != nil {
		return nil, err
	}
	type entry struct{ id, seq int64 }
	var posts []entry
	for range p.Followed {
		records, err := redis.Int64s(c.Receive())
		if err != nil {
			return nil, err
		}
		for i := 0; i < len(records); i += 2 {
			posts = append(posts, entry{records[i], records[i+1]})
		}
	}
	sort.Slice(posts, func(i, j int) bool { return posts[i].seq > posts[j].seq })
	if len(posts) > feedSize {
		posts = posts[:feedSize]
		p.Next = "/following?before=" + num(posts[feedSize-1].seq)
	}
	ids := make([]int64, len(posts))
	for i, post := range posts {
		ids[i] = post.id
	}
	return ids, nil
}
