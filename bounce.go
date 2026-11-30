// Package bounce parses SMTP replies and delivery status notifications
// (DSNs, RFC 3464) into facts and classifies delivery failures
// deterministically, keeping three layers apart:
//
//   - Facts: what the server sent (Reply), the fields of a DSN recipient
//     (Action, Status, Diagnostic-Code), and the context the caller
//     supplied (Stage).
//   - Classification: whether the attempt failed temporarily or
//     permanently (Failure), the likely cause (Category), the evidence that
//     decided both (Basis), and contradictory evidence that was kept rather
//     than resolved (Conflicts).
//   - Recommendations: whether another attempt of the same message is
//     appropriate (Retry) and whether the evidence supports considering the
//     recipient for suppression (Suppression).
//
// A permanent failure is not evidence that the address is invalid. A policy
// rejection, a blocklisted sending IP, a full mailbox or a message that is
// too large are permanent or temporary failures that say nothing against
// the recipient, and Suppression is never SuppressionConsider for them.
//
// Classification uses only the reply code, the enhanced status code, the
// DSN Action and Status fields and the stage. It does not match diagnostic
// text. Enhanced codes that a provider documents outside the IANA registry,
// such as Microsoft's 5.7.606-649 for a banned sending IP, have provider
// rules; they never decide Failure and never give SuppressionConsider.
// CategoryUnknown is a legitimate result, not an error.
//
// ParseDSN returns one Recipient per recipient group; each is classified
// on its own with Recipient.Classify, because one DSN can report failed,
// delayed and delivered recipients together.
//
// The package makes no network calls, reads no files and does not log.
// Results contain the server's text as sent, which may include addresses,
// IP addresses and URLs. ParseReply rejects control characters, but a Reply
// built by the caller, DSN.Header and DSN.OriginalHeader may contain them;
// escaping text for logs and terminals is the caller's responsibility.
package bounce

import (
	"fmt"
	"strconv"
	"strings"
)

// Stage is the SMTP command a reply answered. The zero value, StageUnknown,
// means the caller did not say; the package never infers a stage. A value
// that is not one of the constants is recorded in Basis with the rule
// "unrecognized" and never allows SuppressionConsider.
type Stage string

// Stages of an SMTP transaction.
const (
	StageUnknown Stage = ""
	StageConnect Stage = "connect" // the greeting
	StageHELO    Stage = "helo"    // HELO, EHLO, STARTTLS or AUTH
	StageMAIL    Stage = "mail"    // MAIL FROM
	StageRCPT    Stage = "rcpt"    // RCPT TO
	StageDATA    Stage = "data"    // the reply to DATA itself (354 or an error)
	StageMessage Stage = "message" // the reply after the final dot or BDAT LAST in SMTP

	// StageLMTPRecipient is one of the replies an LMTP server returns after
	// the final dot or BDAT LAST: one per accepted recipient, in RCPT order
	// (RFC 2033 section 4.2). It is recipient evidence, like StageRCPT.
	StageLMTPRecipient Stage = "lmtp_recipient"
)

// Failure says whether a delivery attempt failed, and how.
type Failure string

// Failure values.
const (
	FailureNone      Failure = "none"      // 2xx or 3xx: not a failure
	FailureTemporary Failure = "temporary" // 4xx
	FailurePermanent Failure = "permanent" // 5xx
	FailureUnknown   Failure = "unknown"   // the evidence does not say
)

// Category is the likely cause of a failure, derived from the enhanced
// status code subject and detail (RFC 3463) or, without one, from a small
// set of specific reply codes. A detail that is not in the IANA registry
// takes the category of its subject's X.Y.0 code when that code has one
// (subjects 3, 4, 6 and 7), as RFC 3463 section 2 asks.
type Category string

// Categories.
const (
	CategoryRecipientUnknown     Category = "recipient_unknown"     // X.1.1, X.1.3, X.1.6
	CategoryDomainUnknown        Category = "domain_unknown"        // X.1.2, X.1.10, 556
	CategoryMailboxDisabled      Category = "mailbox_disabled"      // X.2.1
	CategoryMailboxFull          Category = "mailbox_full"          // X.2.2
	CategoryMessageTooLarge      Category = "message_too_large"     // X.2.3, X.3.4, X.7.16
	CategoryRouting              Category = "routing"               // X.2.4, X.4.0, X.4.3, X.4.4, X.4.6
	CategoryExpired              Category = "expired"               // X.4.7
	CategoryServer               Category = "server"                // X.3.0-2, X.3.5, X.4.1, X.4.2, 521
	CategoryProtocol             Category = "protocol"              // X.5.1, X.5.2, X.5.4-6
	CategoryContent              Category = "content"               // X.3.3, X.6.x
	CategoryPolicy               Category = "policy"                // X.7.0-2, X.7.15, X.7.19
	CategoryOwnerChanged         Category = "owner_changed"         // X.7.17, X.7.18
	CategorySenderAuthentication Category = "sender_authentication" // X.7.8, X.7.9, X.7.12-14, X.7.20-27, X.7.29
	CategorySenderAddress        Category = "sender_address"        // X.1.7, X.1.8
	CategoryTransportSecurity    Category = "transport_security"    // X.7.3-7, X.7.10, X.7.11, X.7.30
	CategoryRateLimited          Category = "rate_limited"          // X.4.5, X.5.3, X.7.28
	CategoryUnknown              Category = "unknown"
)

// Retry says whether the sender should attempt the same message again.
type Retry string

// Retry values. Retry is "" when Failure is FailureNone.
const (
	RetryYes     Retry = "yes"
	RetryNo      Retry = "no"
	RetryUnknown Retry = "unknown"
	// RetryWait: the outcome is not final because a reporting MTA is still
	// trying (a DSN recipient with Action delayed). Sending again would
	// duplicate the message; a later DSN, or none, reports the outcome.
	RetryWait Retry = "wait"
)

// Suppression says whether the evidence supports considering the recipient
// for suppression from future messages. The package never decides
// suppression; the caller's policy does.
type Suppression string

// Suppression values. Suppression is "" when Failure is FailureNone.
const (
	// SuppressionConsider: a permanent failure, without conflicts, whose
	// code says the address or its domain does not exist, at a stage where
	// the recipient was evaluated.
	SuppressionConsider Suppression = "consider"
	// SuppressionNo: the evidence points away from the recipient address,
	// such as policy, content, size, rate or sender problems.
	SuppressionNo Suppression = "no"
	// SuppressionUnknown: the evidence does not say.
	SuppressionUnknown Suppression = "unknown"
)

// Source names a piece of evidence used by a classification.
type Source string

// Sources of evidence.
const (
	SourceReplyCode     Source = "reply_code"     // the reply code of an SMTP reply
	SourceEnhancedCode  Source = "enhanced_code"  // the enhanced status code of an SMTP reply
	SourceStage         Source = "stage"          // the stage supplied by the caller
	SourceDSNAction     Source = "dsn_action"     // the Action field of a DSN recipient
	SourceDSNStatus     Source = "dsn_status"     // the Status field of a DSN recipient
	SourceDSNDiagnostic Source = "dsn_diagnostic" // the SMTP reply in a DSN Diagnostic-Code field
)

// Evidence is one step of a classification: what was read and which rule
// used it.
//
// Rule is the identifier of a row in the category tables, such as
// "x.1.recipient", "556.domain" or "microsoft.banned-sender", or one of: "first-digit" (the class of a
// reply code decided Failure), "action" (the DSN Action), "class" (the
// class of the DSN Status), "undefined" (a registered enhanced code that no
// category rule lists), "subject-only" (a detail that is not in the IANA
// registry, classified by its subject), "unregistered" (such a detail under
// a subject that has no general category), "recipient-evaluated" and
// "recipient-not-evaluated" (the stage), and "unrecognized" (a Stage
// outside the constants).
type Evidence struct {
	Source Source `json:"source"`
	Value  string `json:"value"`
	Rule   string `json:"rule"`
}

// ConflictKind names a contradiction between pieces of evidence.
type ConflictKind string

// Conflict kinds.
const (
	// ConflictClassMismatch: the enhanced code's class differs from the
	// reply code's first digit, as in "550 4.2.2" (RFC 2034 section 4
	// requires them to agree).
	ConflictClassMismatch ConflictKind = "class_mismatch"
	// ConflictLineStatusMismatch: lines of a multiline reply carry
	// different enhanced codes.
	ConflictLineStatusMismatch ConflictKind = "line_status_mismatch"
	// ConflictStageCategoryMismatch: a recipient-level code was returned at
	// a stage where no recipient was being evaluated.
	ConflictStageCategoryMismatch ConflictKind = "stage_category_mismatch"
	// ConflictActionStatusMismatch: a DSN Action and Status disagree, such
	// as Action delayed with a 5.x.x Status. Without a valid Status, the
	// reply code in Diagnostic-Code is compared with the Action instead.
	ConflictActionStatusMismatch ConflictKind = "action_status_mismatch"
	// ConflictStatusDiagnosticMismatch: a DSN Status differs from its
	// Diagnostic-Code: in class from the reply code, or in subject or detail
	// from the enhanced code when the Status is not the less specific of the
	// two (such as 5.0.0).
	ConflictStatusDiagnosticMismatch ConflictKind = "status_diagnostic_mismatch"
)

// Conflict is contradictory evidence that the classification kept instead
// of resolving silently.
type Conflict struct {
	Kind   ConflictKind `json:"kind"`
	Detail string       `json:"detail"`
}

// Facts are the observed inputs of a classification.
type Facts struct {
	// Reply is the SMTP reply, or the reply parsed from a DSN
	// Diagnostic-Code; nil when there is none.
	Reply *Reply `json:"reply,omitempty"`
	// Stage is the stage supplied by the caller; always StageUnknown for a
	// DSN recipient.
	Stage Stage `json:"stage,omitempty"`
	// Action, Status and Recipient come from a DSN recipient: its Action
	// field, its Status field, and its Final-Recipient address.
	Action    Action `json:"action,omitempty"`
	Status    Status `json:"status,omitzero"`
	Recipient string `json:"recipient,omitempty"`
}

// Result is a classification with its facts, evidence and recommendations.
// RulesVersion is the RulesVersion of the package that produced it.
type Result struct {
	RulesVersion int         `json:"rules_version"`
	Facts        Facts       `json:"facts"`
	Failure      Failure     `json:"failure"`
	Category     Category    `json:"category,omitempty"`
	Basis        []Evidence  `json:"basis"`
	Conflicts    []Conflict  `json:"conflicts,omitempty"`
	Retry        Retry       `json:"retry,omitempty"`
	Suppression  Suppression `json:"suppression,omitempty"`
}

// String returns a one-line summary, such as "permanent recipient_unknown
// from enhanced code 5.1.1; retry no; suppression consider".
func (r Result) String() string {
	if r.Failure == FailureNone {
		if r.Facts.Action != "" {
			return fmt.Sprintf("none (action %s)", r.Facts.Action)
		}
		if r.Facts.Reply != nil {
			return fmt.Sprintf("none (reply code %d)", r.Facts.Reply.Code)
		}
		return "none"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s", r.Failure, r.Category)
	for _, e := range r.Basis {
		if e.Rule == ruleSubjectOnly || isCategoryRule(e.Rule) {
			fmt.Fprintf(&b, " from %s %s", strings.ReplaceAll(strings.Replace(string(e.Source), "dsn", "DSN", 1), "_", " "), e.Value)
			break
		}
	}
	for _, c := range r.Conflicts {
		fmt.Fprintf(&b, "; conflict %s", c.Kind)
	}
	fmt.Fprintf(&b, "; retry %s; suppression %s", r.Retry, r.Suppression)
	return b.String()
}

// Classify parses reply with ParseReply and classifies it with an unknown
// stage. The error is ParseReply's; an unknown classification is not an
// error.
func Classify(reply string) (Result, error) {
	r, err := ParseReply(reply)
	if err != nil {
		return Result{}, err
	}
	return ClassifyReply(r, StageUnknown), nil
}

// ClassifyReply classifies a parsed reply returned at stage, which may be
// StageUnknown. The same reply and stage always produce the same Result.
//
// The reply code's first digit decides Failure (RFC 5321 section 4.2.1).
// The enhanced code decides Category through a fixed table keyed on its
// subject and detail; when its class disagrees with the reply code, the
// Category still comes from it, a ConflictClassMismatch is recorded, and
// Retry is RetryUnknown. A detail that is not in the IANA registry takes a
// provider rule when one documents it, and otherwise is classified by its
// subject alone; neither ever supports SuppressionConsider. X.1.10 means a
// null MX (RFC 7505) with reply code 556 or no reply code, and an unknown
// recipient with any other reply code, as Microsoft uses it.
// Without a usable enhanced code, only 556 and 521 give a Category; any
// other reply code gives CategoryUnknown.
func ClassifyReply(r Reply, stage Stage) Result {
	return classify(input{reply: &r, stage: stage})
}

type input struct {
	reply     *Reply
	stage     Stage
	dsn       bool
	action    Action
	status    Status
	recipient string
}

func classify(in input) Result {
	res := Result{RulesVersion: RulesVersion, Facts: Facts{Reply: in.reply, Stage: in.stage, Action: in.action, Status: in.status, Recipient: in.recipient}}
	if in.reply != nil {
		res.Conflicts = append(res.Conflicts, replyConflicts(*in.reply)...)
	}
	if in.dsn {
		res.Failure = dsnFailure(in, &res)
	} else {
		res.Failure = failureFromClass(in.reply.Code / 100)
		res.Basis = append(res.Basis, Evidence{Source: SourceReplyCode, Value: strconv.Itoa(in.reply.Code), Rule: "first-digit"})
	}
	if res.Failure == FailureNone {
		return res
	}

	contribution := SuppressionUnknown
	res.Category = CategoryUnknown
	st, src := in.reply.statusOrZero(), SourceEnhancedCode
	if in.dsn {
		st, src = effectiveDSNStatus(in)
	}
	replyCode := 0
	if in.reply != nil {
		replyCode = in.reply.Code
	}
	if rl, ok := matchStatus(st, replyCode); ok {
		res.Category, contribution = rl.category, rl.suppression
		res.Basis = append(res.Basis, Evidence{Source: src, Value: st.String(), Rule: rl.id})
	} else if pr, ok := matchProvider(st); ok {
		res.Category, contribution = pr.category, pr.suppression
		res.Basis = append(res.Basis, Evidence{Source: src, Value: st.String(), Rule: pr.id})
	} else if rl, ok := matchSubject(st); ok {
		res.Category = rl.category
		res.Basis = append(res.Basis, Evidence{Source: src, Value: st.String(), Rule: ruleSubjectOnly})
	} else if !st.IsZero() {
		ruleID := "undefined"
		if !st.Registered() {
			ruleID = "unregistered"
		}
		res.Basis = append(res.Basis, Evidence{Source: src, Value: st.String(), Rule: ruleID})
	}
	if res.Category == CategoryUnknown && in.reply != nil {
		codeSource := SourceReplyCode
		if in.dsn {
			codeSource = SourceDSNDiagnostic
		}
		for _, cr := range codeRules {
			if cr.code == in.reply.Code {
				res.Category, contribution = cr.category, cr.suppression
				res.Basis = append(res.Basis, Evidence{Source: codeSource, Value: strconv.Itoa(in.reply.Code), Rule: cr.id})
				break
			}
		}
	}

	switch in.stage {
	case StageConnect, StageHELO, StageMAIL, StageDATA, StageMessage:
		res.Basis = append(res.Basis, Evidence{Source: SourceStage, Value: string(in.stage), Rule: "recipient-not-evaluated"})
		if contribution == SuppressionConsider {
			res.Conflicts = append(res.Conflicts, Conflict{
				Kind:   ConflictStageCategoryMismatch,
				Detail: fmt.Sprintf("%s is recipient-level but the reply answered %s", res.Category, in.stage),
			})
		}
	case StageRCPT, StageLMTPRecipient:
		res.Basis = append(res.Basis, Evidence{Source: SourceStage, Value: string(in.stage), Rule: "recipient-evaluated"})
	case StageUnknown:
	default:
		res.Basis = append(res.Basis, Evidence{Source: SourceStage, Value: string(in.stage), Rule: "unrecognized"})
		if contribution == SuppressionConsider {
			contribution = SuppressionUnknown
		}
	}

	switch {
	case len(res.Conflicts) > 0 || res.Failure == FailureUnknown:
		res.Retry = RetryUnknown
	case in.dsn && in.action == ActionFailed && res.Failure == FailureTemporary:
		res.Retry = RetryUnknown
	case in.dsn && in.action == ActionDelayed:
		res.Retry = RetryWait
	case res.Failure == FailureTemporary:
		res.Retry = RetryYes
	default:
		res.Retry = RetryNo
	}

	res.Suppression = contribution
	switch in.stage {
	case StageConnect, StageHELO, StageMAIL:
		res.Suppression = SuppressionNo
		if in.stage == StageConnect && in.reply != nil && in.reply.Code == 521 {
			res.Suppression = SuppressionUnknown
		}
	}
	if res.Suppression == SuppressionConsider && (res.Failure != FailurePermanent || len(res.Conflicts) > 0) {
		res.Suppression = SuppressionUnknown
	}
	return res
}

func failureFromClass(class int) Failure {
	switch class {
	case 2, 3:
		return FailureNone
	case 4:
		return FailureTemporary
	case 5:
		return FailurePermanent
	}
	return FailureUnknown
}

func (r *Reply) statusOrZero() Status {
	if r == nil {
		return Status{}
	}
	return r.Status
}

func replyConflicts(r Reply) []Conflict {
	var out []Conflict
	st := r.Status
	if !st.IsZero() && st.Class() != r.Code/100 {
		out = append(out, Conflict{
			Kind:   ConflictClassMismatch,
			Detail: fmt.Sprintf("reply code %d has class %d, enhanced code %s has class %d", r.Code, r.Code/100, st, st.Class()),
		})
	}
	for i, line := range r.Lines {
		if i == 0 {
			continue
		}
		if other, _, ok := splitStatus(line); ok && other != st {
			out = append(out, Conflict{
				Kind:   ConflictLineStatusMismatch,
				Detail: fmt.Sprintf("line %d has enhanced code %s, line 1 has %s", i+1, other, statusOrNone(st)),
			})
			break
		}
	}
	return out
}

func dsnFailure(in input, res *Result) Failure {
	res.Basis = append(res.Basis, Evidence{Source: SourceDSNAction, Value: string(in.action), Rule: "action"})
	class := in.status.Class()
	if in.reply != nil && class != 0 && in.reply.Code/100 != class {
		res.Conflicts = append(res.Conflicts, Conflict{
			Kind:   ConflictStatusDiagnosticMismatch,
			Detail: fmt.Sprintf("Status %s has class %d, Diagnostic-Code reply code %d has class %d", in.status, class, in.reply.Code, in.reply.Code/100),
		})
	}
	if diag := in.reply.statusOrZero(); class != 0 && !diag.IsZero() && diag.Class() == class && diag != in.status && !lessSpecific(in.status, diag) {
		res.Conflicts = append(res.Conflicts, Conflict{
			Kind:   ConflictStatusDiagnosticMismatch,
			Detail: fmt.Sprintf("Status %s differs from the Diagnostic-Code enhanced code %s", in.status, diag),
		})
	}
	fromReply := class == 0 && in.reply != nil
	if fromReply {
		class = in.reply.Code / 100
	}
	mismatch := func(want string) {
		found := "Status " + in.status.String()
		if fromReply {
			found = "Diagnostic-Code reply code " + strconv.Itoa(in.reply.Code)
		}
		res.Conflicts = append(res.Conflicts, Conflict{
			Kind:   ConflictActionStatusMismatch,
			Detail: fmt.Sprintf("Action %s with %s; expected class %s", in.action, found, want),
		})
	}
	switch in.action {
	case ActionRelayed:
		return FailureNone
	case ActionDelivered, ActionExpanded:
		if class == 4 || class == 5 {
			mismatch("2")
		}
		return FailureNone
	case ActionDelayed:
		if class == 5 || class == 2 {
			mismatch("4")
		}
		return FailureTemporary
	case ActionFailed:
		if fromReply {
			res.Basis = append(res.Basis, Evidence{Source: SourceDSNDiagnostic, Value: strconv.Itoa(in.reply.Code), Rule: "first-digit"})
		} else if class != 0 {
			res.Basis = append(res.Basis, Evidence{Source: SourceDSNStatus, Value: in.status.String(), Rule: "class"})
		}
		if class == 2 {
			mismatch("4 or 5")
			return FailureUnknown
		}
		f := failureFromClass(class)
		if f == FailureNone {
			return FailureUnknown
		}
		return f
	}
	return FailureUnknown
}

func effectiveDSNStatus(in input) (Status, Source) {
	st := in.status
	diag := in.reply.statusOrZero()
	if diag.IsZero() || (!st.IsZero() && diag.Class() != st.Class()) {
		return st, SourceDSNStatus
	}
	if st.IsZero() || lessSpecific(st, diag) {
		return diag, SourceDSNDiagnostic
	}
	return st, SourceDSNStatus
}

func lessSpecific(st, diag Status) bool {
	return st.Subject() == 0 || (st.Detail() == 0 && diag.Subject() == st.Subject())
}

func isCategoryRule(id string) bool {
	for _, r := range statusRules {
		if r.id == id {
			return true
		}
	}
	for _, r := range codeRules {
		if r.id == id {
			return true
		}
	}
	for _, r := range providerRules {
		if r.id == id {
			return true
		}
	}
	return false
}

func statusOrNone(s Status) string {
	if s.IsZero() {
		return "none"
	}
	return s.String()
}
