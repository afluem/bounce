package bounce

import "slices"

// RulesVersion identifies the classification rules. It grows by one in
// every release that changes the Result of any input, so a stored Result
// can be traced to the rules that produced it.
const RulesVersion = 2

type rule struct {
	id          string
	subject     int
	details     []int
	category    Category
	suppression Suppression
	replyCode   int
}

var statusRules = []rule{
	{"x.1.null-mx", 1, []int{10}, CategoryDomainUnknown, SuppressionConsider, 556},
	{"x.1.recipient", 1, []int{1, 3, 6, 10}, CategoryRecipientUnknown, SuppressionConsider, 0},
	{"x.1.system", 1, []int{2}, CategoryDomainUnknown, SuppressionUnknown, 0},
	{"x.1.sender", 1, []int{7, 8}, CategorySenderAddress, SuppressionNo, 0},
	{"x.2.disabled", 2, []int{1}, CategoryMailboxDisabled, SuppressionUnknown, 0},
	{"x.2.full", 2, []int{2}, CategoryMailboxFull, SuppressionNo, 0},
	{"x.2.length", 2, []int{3}, CategoryMessageTooLarge, SuppressionNo, 0},
	{"x.2.list", 2, []int{4}, CategoryRouting, SuppressionUnknown, 0},
	{"x.3.server", 3, []int{0, 1, 2, 5}, CategoryServer, SuppressionNo, 0},
	{"x.3.features", 3, []int{3}, CategoryContent, SuppressionNo, 0},
	{"x.3.size", 3, []int{4}, CategoryMessageTooLarge, SuppressionNo, 0},
	{"x.4.routing", 4, []int{0, 3, 4, 6}, CategoryRouting, SuppressionUnknown, 0},
	{"x.4.connection", 4, []int{1, 2}, CategoryServer, SuppressionUnknown, 0},
	{"x.4.congestion", 4, []int{5}, CategoryRateLimited, SuppressionNo, 0},
	{"x.4.expired", 4, []int{7}, CategoryExpired, SuppressionNo, 0},
	{"x.5.protocol", 5, []int{1, 2, 4, 5, 6}, CategoryProtocol, SuppressionNo, 0},
	{"x.5.recipients", 5, []int{3}, CategoryRateLimited, SuppressionNo, 0},
	{"x.6.content", 6, nil, CategoryContent, SuppressionNo, 0},
	{"x.7.policy", 7, []int{0, 1, 2, 15, 19}, CategoryPolicy, SuppressionNo, 0},
	{"x.7.owner-changed", 7, []int{17, 18}, CategoryOwnerChanged, SuppressionConsider, 0},
	{"x.7.transport", 7, []int{3, 4, 5, 6, 7, 10, 11, 30}, CategoryTransportSecurity, SuppressionNo, 0},
	{"x.7.credentials", 7, []int{8, 9, 12, 13, 14}, CategorySenderAuthentication, SuppressionNo, 0},
	{"x.7.priority-size", 7, []int{16}, CategoryMessageTooLarge, SuppressionNo, 0},
	{"x.7.authentication", 7, []int{20, 21, 22, 23, 24, 25, 26, 27, 29}, CategorySenderAuthentication, SuppressionNo, 0},
	{"x.7.flood", 7, []int{28}, CategoryRateLimited, SuppressionNo, 0},
}

type detailRange struct{ lo, hi int }

type providerRule struct {
	id          string
	provider    string
	source      string
	class       int
	subject     int
	details     []detailRange
	category    Category
	suppression Suppression
}

const (
	sourceExchangeNDR   = "https://learn.microsoft.com/en-us/exchange/mail-flow-best-practices/non-delivery-reports-in-exchange-online/non-delivery-reports-in-exchange-online"
	sourceOutlookSender = "https://techcommunity.microsoft.com/blog/microsoftdefenderforoffice365blog/strengthening-email-ecosystem-outlook%E2%80%99s-new-requirements-for-high%E2%80%90volume-senders/4399730"
)

func one(d int) detailRange { return detailRange{d, d} }

var providerRules = []providerRule{
	{"microsoft.restricted", "Microsoft Exchange Online", sourceExchangeNDR, 4, 7,
		[]detailRange{{500, 699}, {850, 899}},
		CategoryPolicy, SuppressionNo},
	{"microsoft.banned-sender", "Microsoft Exchange Online", sourceExchangeNDR, 0, 7,
		[]detailRange{{501, 503}, one(511), {606, 649}, one(705), one(708), one(750), one(800)},
		CategoryPolicy, SuppressionNo},
	{"microsoft.blocked", "Microsoft Exchange Online", sourceExchangeNDR, 0, 7,
		[]detailRange{one(64), one(506), one(507), one(510), one(513), one(520), one(703)},
		CategoryPolicy, SuppressionNo},
	{"microsoft.sender-not-allowed", "Microsoft Exchange Online", sourceExchangeNDR, 0, 7,
		[]detailRange{one(124), {133, 136}},
		CategoryPolicy, SuppressionNo},
	{"microsoft.rate", "Microsoft Exchange Online", sourceExchangeNDR, 0, 7,
		[]detailRange{one(232), one(233), one(236), one(508)},
		CategoryRateLimited, SuppressionNo},
	{"microsoft.authentication", "Microsoft Exchange Online", sourceExchangeNDR, 0, 7,
		[]detailRange{one(57), one(367), one(509)},
		CategorySenderAuthentication, SuppressionNo},
	{"microsoft.authentication-level", "Outlook.com", sourceOutlookSender, 0, 7,
		[]detailRange{one(515)},
		CategorySenderAuthentication, SuppressionNo},
	{"microsoft.dane", "Microsoft Exchange Online", sourceExchangeNDR, 0, 7,
		[]detailRange{{321, 325}},
		CategoryTransportSecurity, SuppressionNo},
	{"microsoft.from-header", "Microsoft Exchange Online", sourceExchangeNDR, 0, 7,
		[]detailRange{one(512)},
		CategoryContent, SuppressionNo},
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

func matchStatus(st Status, replyCode int) (rule, bool) {
	if st.IsZero() || !st.Registered() {
		return rule{}, false
	}
	for _, r := range statusRules {
		if r.subject != st.Subject() {
			continue
		}
		if r.replyCode != 0 && replyCode != 0 && replyCode != r.replyCode {
			continue
		}
		if r.details == nil || slices.Contains(r.details, st.Detail()) {
			return r, true
		}
	}
	return rule{}, false
}

func matchProvider(st Status) (providerRule, bool) {
	if st.IsZero() || st.Registered() {
		return providerRule{}, false
	}
	for _, r := range providerRules {
		if r.subject != st.Subject() || (r.class != 0 && r.class != st.Class()) {
			continue
		}
		for _, d := range r.details {
			if st.Detail() >= d.lo && st.Detail() <= d.hi {
				return r, true
			}
		}
	}
	return providerRule{}, false
}
