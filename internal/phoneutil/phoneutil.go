package phoneutil

import "strings"

// NormalizeDigits strips non-digits for loose matching (E.164 vs local formats).
func NormalizeDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// SubscriberDigitsSQL strips the common phone punctuation from
// subscribers.phone in SQL. Migrations index this exact expression (and
// SubscriberLast10SQL), so queries must use these constants verbatim for
// SQLite to match the expression indexes.
const SubscriberDigitsSQL = `replace(replace(replace(replace(replace(replace(coalesce(phone, ''), '+', ''), ' ', ''), '-', ''), '(', ''), ')', ''), '.', '')`

// SubscriberLast10SQL is the last-10-digit suffix of SubscriberDigitsSQL.
const SubscriberLast10SQL = `substr(` + SubscriberDigitsSQL + `, -10)`

// Last10 returns the last ten characters of already-normalized digits, or ""
// when there are fewer than ten.
func Last10(digits string) string {
	if len(digits) < 10 {
		return ""
	}
	return digits[len(digits)-10:]
}
