package campaignledger

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/compdani/list_pocket/models"
	"github.com/jmoiron/sqlx"
)

// DeliveryRisks counts people, even when they belong to multiple selected lists.
// Only compare deliveries from campaigns attached to a selected, permitted list.
type DeliveryRisks struct {
	Count     int `json:"-"`
	Fatigue   int `json:"fatigue"`
	Recent    int `json:"recent"`
	Duplicate int `json:"duplicate"`
	Missing   int `json:"missing"`
}

var subscriberField = regexp.MustCompile(`\.Subscriber\.(Name|FirstName|LastName|Email|Phone|Attribs\.[a-zA-Z_][a-zA-Z_0-9]*)\b`)
var templateAction = regexp.MustCompile(`(?s)\{\{.*?\}\}`)

func CheckDelivery(ctx context.Context, db sqlx.ExtContext, c models.Campaign, lists []string, checkFields bool, scope FatigueScope) (DeliveryRisks, error) {
	var result DeliveryRisks
	var conditions []string
	var paths []any
	if checkFields {
		seen := map[string]bool{}
		parts := []string{c.Subject, c.SubjectB, c.ResendSubject, c.Body, c.TemplateBody}
		for _, step := range c.DeliveryRules.Steps {
			parts = append(parts, step.Subject)
		}
		for _, part := range parts {
			for _, action := range templateAction.FindAllString(part, -1) {
				for _, match := range subscriberField.FindAllStringSubmatch(action, -1) {
					field := match[1]
					if seen[field] || len(seen) >= 32 {
						continue
					}
					seen[field] = true
					col := map[string]string{"Name": "s.name", "Email": "s.email", "FirstName": "s.first_name", "LastName": "s.last_name", "Phone": "s.phone"}[field]
					if col == "" {
						col = "json_extract(s.attribs,?)"
						paths = append(paths, "$."+strings.TrimPrefix(field, "Attribs."))
					}
					conditions = append(conditions, "trim(COALESCE("+col+",''))=''")
				}
			}
		}
	}
	missing := "0"
	if len(conditions) > 0 {
		missing = strings.Join(conditions, " OR ")
	}
	q, args, err := draftAudienceSQL(c, lists, "DISTINCT s.id, ("+missing+") AS absent", paths...)
	if err != nil {
		return result, err
	}
	ids, err := json.Marshal(lists)
	if err != nil {
		return result, err
	}
	q = `WITH audience AS MATERIALIZED (` + q + `),
 previous AS MATERIALIZED (
   SELECT p.id, trim(p.subject) IN (trim(?),NULLIF(trim(?),'')) AS matches_a,
     trim(p.subject_b) IN (trim(?),NULLIF(trim(?),'')) AS matches_b,
     json_extract(p.subject_test,'$.winner') AS winner, trim(p.body)=trim(?) AS same_body
   FROM campaigns p
   WHERE p.id!=? AND (p.messenger='email' OR p.messenger LIKE 'email-%')
     AND p.id IN (SELECT campaign_id FROM campaign_lists WHERE list_id IN (SELECT value FROM json_each(?)))
     AND EXISTS (SELECT 1 FROM campaign_send_ledger l WHERE l.campaign_id=p.id AND l.status='sent'
         AND l.updated>=datetime('now','-7 days'))
 ), prior AS (
   SELECT l.subscriber_id, max(l.updated >= datetime('now','-1 day')) AS recent, max(p.same_body AND
     CASE WHEN COALESCE(NULLIF(l.subject_variant,''),p.winner)='B' THEN p.matches_b ELSE p.matches_a END) AS duplicate
   FROM previous p JOIN campaign_send_ledger l ON l.campaign_id=p.id
   JOIN audience a ON a.id=l.subscriber_id
   WHERE l.status='sent' AND l.updated>=datetime('now','-7 days')
   GROUP BY l.subscriber_id
 )
 SELECT count(*),count(*) FILTER(WHERE recent),count(*) FILTER(WHERE duplicate),count(*) FILTER(WHERE absent),count(f.emails)
 FROM audience LEFT JOIN prior ON prior.subscriber_id=audience.id
 LEFT JOIN (` + fatigueSQL + `) f ON f.subscriber_id=audience.id`
	args = append(args, c.Subject, c.SubjectB, c.Subject, c.SubjectB, c.Body, c.RecordID, string(ids))
	args = append(args, scope.args(c.RecordID)...)
	err = db.QueryRowxContext(ctx, q, args...).Scan(&result.Count, &result.Recent, &result.Duplicate, &result.Missing, &result.Fatigue)
	return result, err
}

// SharedRecipients compares current eligibility across lists without exposing addresses.
func SharedRecipients(ctx context.Context, db sqlx.ExtContext, left, right string) (int, error) {
	a, args, err := eligibleQueryArgs(db, left, false)
	if err != nil {
		return 0, err
	}
	b, other, err := eligibleQueryArgs(db, right, false)
	if err != nil {
		return 0, err
	}
	var n int
	err = sqlx.GetContext(ctx, db, &n, "SELECT count(*) FROM ("+a+" INTERSECT "+b+")", append(args, other...)...)
	return n, err
}

// FatigueScope limits cross-list counts to campaigns the viewer may inspect.
type FatigueScope struct {
	All   bool
	Lists []string
}

const fatigueSQL = `SELECT l.subscriber_id, count(*) AS emails
 FROM campaign_send_ledger l JOIN campaigns p ON p.id=l.campaign_id
 WHERE l.subscriber_id IN (SELECT id FROM audience)
 AND p.id!=? AND (p.messenger='email' OR p.messenger LIKE 'email-%')
 AND l.status='sent' AND l.updated>=datetime('now','-7 days')
 AND (? OR EXISTS (SELECT 1 FROM campaign_lists cl WHERE cl.campaign_id=p.id AND cl.list_id IN (SELECT value FROM json_each(?))))
 GROUP BY l.subscriber_id HAVING count(*)>=3`

func (scope FatigueScope) args(id string) []any {
	raw, _ := json.Marshal(scope.Lists)
	return []any{id, scope.All, string(raw)}
}
