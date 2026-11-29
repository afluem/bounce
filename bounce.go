// Package bounce parses SMTP replies into facts and classifies delivery
// failures deterministically, keeping three layers apart:
//
//   - Facts: what the server sent (Reply) and the context the caller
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
// Classification uses only the reply code, the enhanced status code and
// the stage. It does not match diagnostic text and has no provider-specific
// rules. CategoryUnknown is a legitimate result, not an error.
//
// The package makes no network calls, reads no files and does not log.
// Results contain the server's text as sent, which may include addresses,
// IP addresses and URLs. ParseReply rejects control characters, but a Reply
// built by the caller may contain them; escaping text for logs and
// terminals is the caller's responsibility.
package bounce

import (
	"fmt"
	"strconv"
	"strings"
)

// Stage is the SMTP command a reply answered. The zero value, StageUnknown,
// means the caller did not say; the package never infers a stage.
type Stage string

// Stages of an SMTP transaction.
const (
	StageUnknown Stage = ""
	StageConnect Stage = "connect" // the greeting
	StageHELO    Stage = "helo"    // HELO, EHLO, STARTTLS or AUTH
	StageMAIL    Stage = "mail"    // MAIL FROM
	StageRCPT    Stage = "rcpt"    // RCPT TO
	StageDATA    Stage = "data"    // the reply to DATA itself (354 or an error)
	StageMessage Stage = "message" // the reply after the final dot or BDAT LAST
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
// set of specific reply codes.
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
	CategoryPolicy               Category = "policy"                // X.7.0-2, X.7.15, X.7.17-19
	CategorySenderAuthentication Category = "sender_authentication" // X.7.8, X.7.9, X.7.12-14, X.7.20-27, X.7.29
	CategorySenderAddress        Category = "sender_address"        // X.1.7, X.1.8
	CategoryTransportSecurity    Category = "transport_security"    // X.7.3-7, X.7.10, X.7.11, X.7.30
	CategoryRateLimited          Category = "rate_limited"          // X.4.5, X.5.3, X.7.28
	CategoryUnknown              Category = "unknown"
)

// Retry says whether another attempt of the same message is appropriate.
type Retry string

// Retry values. Retry is "" when Failure is FailureNone.
const (
	RetryYes     Retry = "yes"
	RetryNo      Retry = "no"
	RetryUnknown Retry = "unknown"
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
	SourceReplyCode    Source = "reply_code"
	SourceEnhancedCode Source = "enhanced_code"
	SourceStage        Source = "stage"
)

// Evidence is one step of a classification: what was read and which rule
// used it.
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
)

// Conflict is contradictory evidence that the classification kept instead
// of resolving silently.
type Conflict struct {
	Kind   ConflictKind `json:"kind"`
	Detail string       `json:"detail"`
}

// Facts are the observed inputs of a classification.
type Facts struct {
	Reply Reply `json:"reply"`
	Stage Stage `json:"stage,omitempty"`
}

// Result is a classification with its facts, evidence and recommendations.
type Result struct {
	Facts       Facts       `json:"facts"`
	Failure     Failure     `json:"failure"`
	Category    Category    `json:"category,omitempty"`
	Basis       []Evidence  `json:"basis"`
	Conflicts   []Conflict  `json:"conflicts,omitempty"`
	Retry       Retry       `json:"retry,omitempty"`
	Suppression Suppression `json:"suppression,omitempty"`
}

// String returns a one-line summary, such as "permanent recipient_unknown
// from enhanced code 5.1.1; retry no; suppression consider".
func (r Result) String() string {
	if r.Failure == FailureNone {
		return fmt.Sprintf("none (reply code %d)", r.Facts.Reply.Code)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s", r.Failure, r.Category)
	for _, e := range r.Basis {
		if e.Source == SourceEnhancedCode || (e.Source == SourceReplyCode && e.Rule != "first-digit") {
			fmt.Fprintf(&b, " from %s %s", strings.ReplaceAll(string(e.Source), "_", " "), e.Value)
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
// Retry is RetryUnknown. Without a usable enhanced code, only 556 and 521
// give a Category; any other reply code gives CategoryUnknown.
func ClassifyReply(r Reply, stage Stage) Result {
	res := Result{Facts: Facts{Reply: r, Stage: stage}}
	codeValue := strconv.Itoa(r.Code)
	switch r.Code / 100 {
	case 2, 3:
		res.Failure = FailureNone
	case 4:
		res.Failure = FailureTemporary
	case 5:
		res.Failure = FailurePermanent
	default:
		res.Failure = FailureUnknown
	}
	res.Basis = append(res.Basis, Evidence{Source: SourceReplyCode, Value: codeValue, Rule: "first-digit"})

	st := r.Status
	if !st.IsZero() && st.Class() != r.Code/100 {
		res.Conflicts = append(res.Conflicts, Conflict{
			Kind:   ConflictClassMismatch,
			Detail: fmt.Sprintf("reply code %d has class %d, enhanced code %s has class %d", r.Code, r.Code/100, st, st.Class()),
		})
	}
	for i, line := range r.Lines {
		if i == 0 {
			continue
		}
		if other, _, ok := splitStatus(line); ok && other != st {
			res.Conflicts = append(res.Conflicts, Conflict{
				Kind:   ConflictLineStatusMismatch,
				Detail: fmt.Sprintf("line %d has enhanced code %s, line 1 has %s", i+1, other, statusOrNone(st)),
			})
			break
		}
	}
	if res.Failure == FailureNone {
		return res
	}

	contribution := SuppressionUnknown
	res.Category = CategoryUnknown
	if rl, ok := matchStatus(st); ok {
		res.Category, contribution = rl.category, rl.suppression
		res.Basis = append(res.Basis, Evidence{Source: SourceEnhancedCode, Value: st.String(), Rule: rl.id})
	} else if !st.IsZero() {
		ruleID := "undefined"
		if !st.Registered() {
			ruleID = "unregistered"
		}
		res.Basis = append(res.Basis, Evidence{Source: SourceEnhancedCode, Value: st.String(), Rule: ruleID})
	}
	if res.Category == CategoryUnknown {
		for _, cr := range codeRules {
			if cr.code == r.Code {
				res.Category, contribution = cr.category, cr.suppression
				res.Basis = append(res.Basis, Evidence{Source: SourceReplyCode, Value: codeValue, Rule: cr.id})
				break
			}
		}
	}

	switch stage {
	case StageConnect, StageHELO, StageMAIL, StageDATA, StageMessage:
		res.Basis = append(res.Basis, Evidence{Source: SourceStage, Value: string(stage), Rule: "recipient-not-evaluated"})
		if contribution == SuppressionConsider {
			res.Conflicts = append(res.Conflicts, Conflict{
				Kind:   ConflictStageCategoryMismatch,
				Detail: fmt.Sprintf("%s is recipient-level but the reply answered %s", res.Category, stage),
			})
		}
	case StageRCPT:
		res.Basis = append(res.Basis, Evidence{Source: SourceStage, Value: string(stage), Rule: "recipient-evaluated"})
	}

	switch {
	case len(res.Conflicts) > 0 || res.Failure == FailureUnknown:
		res.Retry = RetryUnknown
	case res.Failure == FailureTemporary:
		res.Retry = RetryYes
	default:
		res.Retry = RetryNo
	}

	res.Suppression = contribution
	switch stage {
	case StageConnect, StageHELO, StageMAIL:
		res.Suppression = SuppressionNo
	}
	if res.Suppression == SuppressionConsider && (res.Failure != FailurePermanent || len(res.Conflicts) > 0) {
		res.Suppression = SuppressionUnknown
	}
	return res
}

func statusOrNone(s Status) string {
	if s.IsZero() {
		return "none"
	}
	return s.String()
}
