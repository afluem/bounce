package bounce

import "slices"

type rule struct {
	id          string
	subject     int
	details     []int
	category    Category
	suppression Suppression
}

var statusRules = []rule{
	{"x.1.recipient", 1, []int{1, 3, 6}, CategoryRecipientUnknown, SuppressionConsider},
	{"x.1.null-mx", 1, []int{10}, CategoryDomainUnknown, SuppressionConsider},
	{"x.1.system", 1, []int{2}, CategoryDomainUnknown, SuppressionUnknown},
	{"x.1.sender", 1, []int{7, 8}, CategorySenderAddress, SuppressionNo},
	{"x.2.disabled", 2, []int{1}, CategoryMailboxDisabled, SuppressionUnknown},
	{"x.2.full", 2, []int{2}, CategoryMailboxFull, SuppressionNo},
	{"x.2.length", 2, []int{3}, CategoryMessageTooLarge, SuppressionNo},
	{"x.2.list", 2, []int{4}, CategoryRouting, SuppressionUnknown},
	{"x.3.server", 3, []int{0, 1, 2, 5}, CategoryServer, SuppressionNo},
	{"x.3.features", 3, []int{3}, CategoryContent, SuppressionNo},
	{"x.3.size", 3, []int{4}, CategoryMessageTooLarge, SuppressionNo},
	{"x.4.routing", 4, []int{0, 3, 4, 6}, CategoryRouting, SuppressionUnknown},
	{"x.4.connection", 4, []int{1, 2}, CategoryServer, SuppressionUnknown},
	{"x.4.congestion", 4, []int{5}, CategoryRateLimited, SuppressionNo},
	{"x.4.expired", 4, []int{7}, CategoryExpired, SuppressionNo},
	{"x.5.protocol", 5, []int{1, 2, 4, 5, 6}, CategoryProtocol, SuppressionNo},
	{"x.5.recipients", 5, []int{3}, CategoryRateLimited, SuppressionNo},
	{"x.6.content", 6, nil, CategoryContent, SuppressionNo},
	{"x.7.policy", 7, []int{0, 1, 2, 15, 19}, CategoryPolicy, SuppressionNo},
	{"x.7.owner-changed", 7, []int{17, 18}, CategoryPolicy, SuppressionUnknown},
	{"x.7.transport", 7, []int{3, 4, 5, 6, 7, 10, 11, 30}, CategoryTransportSecurity, SuppressionNo},
	{"x.7.credentials", 7, []int{8, 9, 12, 13, 14}, CategorySenderAuthentication, SuppressionNo},
	{"x.7.priority-size", 7, []int{16}, CategoryMessageTooLarge, SuppressionNo},
	{"x.7.authentication", 7, []int{20, 21, 22, 23, 24, 25, 26, 27, 29}, CategorySenderAuthentication, SuppressionNo},
	{"x.7.flood", 7, []int{28}, CategoryRateLimited, SuppressionNo},
}

var codeRules = []struct {
	id          string
	code        int
	category    Category
	suppression Suppression
}{
	{"556.domain", 556, CategoryDomainUnknown, SuppressionConsider},
	{"521.host", 521, CategoryServer, SuppressionUnknown},
}

const ruleSubjectOnly = "subject-only"

func matchSubject(st Status) (rule, bool) {
	if st.IsZero() || st.Registered() {
		return rule{}, false
	}
	for _, r := range statusRules {
		if r.subject == st.Subject() && (r.details == nil || slices.Contains(r.details, 0)) {
			return r, true
		}
	}
	return rule{}, false
}

func matchStatus(st Status) (rule, bool) {
	if st.IsZero() || !st.Registered() {
		return rule{}, false
	}
	for _, r := range statusRules {
		if r.subject != st.Subject() {
			continue
		}
		if r.details == nil {
			return r, true
		}
		for _, d := range r.details {
			if d == st.Detail() {
				return r, true
			}
		}
	}
	return rule{}, false
}
