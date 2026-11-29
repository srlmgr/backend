package models

const (
	ResultEntryStateDQ     = "dq"
	ResultEntryStateIgnore = "ignore"
)

func IsResultEntryDQ(entry *ResultEntry) bool {
	return entry != nil && entry.State == ResultEntryStateDQ
}

func IsResultEntryIgnored(entry *ResultEntry) bool {
	return entry != nil && entry.State == ResultEntryStateIgnore
}

func IsResultEntryExcluded(entry *ResultEntry) bool {
	return IsResultEntryDQ(entry) || IsResultEntryIgnored(entry)
}
