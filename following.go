package main

import (
	"sort"

	"github.com/gomodule/redigo/redis"
)

var readReminders = script("role_reminders", "authority", "ballots", "revoke")

type roleNotice struct{ Label, URL string }

func (p *page) roleNotice(sub, path, label string) {
	link := "/" + path
	if sub != "" {
		link += "?sub=" + sub
	}
	p.RoleNotices = append(p.RoleNotices, roleNotice{label + communityLabel(sub), link})
}

type pendingRole struct {
	sub, candidate, round string
	admins                bool
}

func (p *page) navigation() error {
	var checks []pendingRole
	if p.User.Mod {
		checks = append(checks, pendingRole{})
	}
	for _, sub := range p.User.Founds {
		checks = append(checks, pendingRole{sub: sub})
	}
	if err := p.headerControls(checks); err != nil {
		return err
	}
	return p.roleReminders(checks)
}

// A single pipeline suffices when there are no open ballots. Following
// reuses the same subscription snapshot it used to build the feed.
func (p *page) headerControls(checks []pendingRole) error {
	c := p.primary.Get()
	defer c.Close()
	fields := []any{&p.UnreadReplies}
	if err := c.Send("ZCARD", p.prefix+"alerts:"+p.viewer()); err != nil {
		return err
	}
	if err := c.Send("ZRANGEBYSCORE", p.prefix+"founder-invites:"+p.viewer(), "("+num(p.Now), "+inf", "LIMIT", 0, 21); err != nil {
		return err
	}
	fields = append(fields, &p.Invitations)
	for i, check := range checks {
		sub := check.sub
		if err := c.Send("HGET", electionKey(p.prefix+"founder-election", sub), "candidate"); err != nil {
			return err
		}
		if err := c.Send("GET", electionKey(p.prefix+"founder-round", sub)); err != nil {
			return err
		}
		if err := c.Send("EXISTS", p.prefix+"ballots:"+sub); err != nil {
			return err
		}
		fields = append(fields, &checks[i].candidate, &checks[i].round, &checks[i].admins)
	}
	if p.Followed == nil {
		if err := c.Send("SMEMBERS", p.prefix+"following:"+p.viewer()); err != nil {
			return err
		}
		fields = append(fields, &p.Followed)
	}
	// The global queue already includes every community. Local moderators
	// only get counts from their own queues, including "check:" for Home.
	if p.User.Mod {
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

// A single extra round trip handles all open votes, including concurrent
// nominations of the same member by unrelated communities.
func (p *page) roleReminders(checks []pendingRole) error {
	args := []any{p.prefix, p.viewer(), p.Now}
	for _, sub := range p.Invitations {
		if p.View != "founders" || p.Sub != sub {
			args = append(args, "invite", sub, "")
		}
	}
	for _, check := range checks {
		sub := check.sub
		if check.candidate != "" && (p.View != "founders" || p.Sub != sub) {
			args = append(args, check.round, sub, p.founderMarker(sub, check.round))
		}
		if check.admins && (p.View != "moderators" || p.Sub != sub) {
			args = append(args, "admin", sub, p.adminSeed(p.viewer(), sub))
		}
	}
	if len(args) == 3 {
		return nil
	}
	c := p.primary.Get()
	rows, err := redis.Values(readReminders.Do(c, args...))
	c.Close()
	if err != nil {
		return err
	}
	for _, raw := range rows {
		row, err := redis.Strings(raw, nil)
		if err != nil {
			return err
		}
		switch row[1] {
		case "invite":
			p.roleNotice(row[0], "founders", "You’ve been nominated as a founder of ")
		case "vote":
			p.roleNotice(row[0], "founders", "Founder vote in ")
		case "subject":
			p.roleNotice(row[0], "founders", "Vote on your founder role in ")
		case "admin":
			p.roleNotice(row[0], "moderators", "Admin vote in ")
		}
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
