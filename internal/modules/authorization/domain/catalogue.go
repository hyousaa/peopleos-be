package domain

import "sort"

var cataloguePairs = [][2]string{
	{"user", "read"}, {"user", "create"}, {"user", "update"}, {"user", "deactivate"},
	{"role", "read"}, {"role", "create"}, {"role", "update"}, {"role", "deactivate"},
	{"organisation", "read"},
	{"department", "read"}, {"department", "create"}, {"department", "update"}, {"department", "deactivate"},
	{"position", "read"}, {"position", "create"}, {"position", "update"}, {"position", "deactivate"},
	{"employee", "read"}, {"employee", "create"}, {"employee", "update"}, {"employee", "change-request"}, {"employee", "change-status"},
	{"request", "read"}, {"request", "create"}, {"request", "cancel"},
	{"approval", "read"}, {"approval", "decide"},
	{"leave", "read"}, {"leave", "request"},
	{"leave-policy", "read"}, {"leave-policy", "manage"},
	{"workflow", "read"}, {"workflow", "configure"},
	{"audit", "read"},
	{"dashboard", "read"},
}

func Catalogue() []Permission {
	result := make([]Permission, 0, len(cataloguePairs))
	for _, pair := range cataloguePairs {
		result = append(result, Permission{Resource: pair[0], Action: pair[1], Key: pair[0] + ":" + pair[1]})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Key < result[j].Key })
	return result
}
