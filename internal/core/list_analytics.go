package core

import "time"

type ListActivity struct {
	Date          string `json:"date"`
	Subscriptions int    `json:"subscriptions"`
	Unsubscribes  int    `json:"unsubscribes"`
	Views         *int   `json:"views,omitempty"`
}

type ListCampaign struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Created string `json:"created"`
}

type ListCampaignPage struct {
	Results []ListCampaign `json:"results"`
	Total   int            `json:"total"`
	PerPage int            `json:"per_page"`
}

type ListAnalytics struct {
	Activity  []ListActivity    `json:"activity"`
	Campaigns *ListCampaignPage `json:"campaigns,omitempty"`
}

// ListAnalytics uses inclusive UTC dates. Weeks start on the requested first day.
// Membership rows only retain the latest status, so updated approximates unsubscribe time.
func (c *Core) ListAnalytics(id string, from, to time.Time, interval string, campaigns, views bool, offset, limit int) (ListAnalytics, error) {
	var out ListAnalytics
	buckets := map[string]int{}
	for day, i := from, 0; !day.After(to); day, i = day.AddDate(0, 0, 1), i+1 {
		if i == 0 || interval == "day" || (interval == "week" && i%7 == 0) || (interval == "month" && day.Day() == 1) {
			point := ListActivity{Date: day.Format(time.DateOnly)}
			if views && campaigns {
				point.Views = new(int)
			}
			out.Activity = append(out.Activity, point)
		}
		buckets[day.Format(time.DateOnly)] = len(out.Activity) - 1
	}
	start, end := from.Format(time.DateOnly), to.AddDate(0, 0, 1).Format(time.DateOnly)
	accumulate := func(query string, add func(*ListActivity, int)) error {
		var rows []struct {
			Day string
			N   int
		}
		if err := c.db.Select(&rows, query, id, start, end); err != nil {
			return err
		}
		for _, r := range rows {
			if idx, ok := buckets[r.Day]; ok {
				add(&out.Activity[idx], r.N)
			}
		}
		return nil
	}
	if err := accumulate(`SELECT substr(created,1,10) AS day,count(*) AS n FROM subscriber_lists
		WHERE list_id=? AND created>=? AND created<? GROUP BY day`, func(p *ListActivity, n int) { p.Subscriptions += n }); err != nil {
		return out, err
	}
	if err := accumulate(`SELECT substr(updated,1,10) AS day,count(*) AS n FROM subscriber_lists
		WHERE list_id=? AND status='unsubscribed' AND updated>=? AND updated<? GROUP BY day`, func(p *ListActivity, n int) { p.Unsubscribes += n }); err != nil {
		return out, err
	}
	if !campaigns {
		return out, nil
	}
	const target = ` IN (SELECT campaign_id FROM campaign_lists WHERE list_id=?)`
	if views {
		if err := accumulate(`SELECT substr(created,1,10) AS day,count(*) AS n FROM campaign_views
			WHERE campaign_id`+target+` AND created>=? AND created<? AND COALESCE(is_suspected_privacy_open,0)=0 GROUP BY day`,
			func(p *ListActivity, n int) { *p.Views += n }); err != nil {
			return out, err
		}
	}
	page := &ListCampaignPage{Results: []ListCampaign{}, PerPage: limit}
	out.Campaigns = page
	if err := c.db.Get(&page.Total, `SELECT count(*) FROM campaigns WHERE id`+target, id); err != nil {
		return out, err
	}
	err := c.db.Select(&page.Results, `SELECT id,name,status,created FROM campaigns WHERE id`+target+` ORDER BY created DESC,id DESC LIMIT ? OFFSET ?`, id, limit, offset)
	return out, err
}
