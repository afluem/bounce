package bounce_test

import (
	"errors"
	"fmt"
	"net/textproto"
	"strings"

	"github.com/afluem/bounce"
)

func ExampleClassify() {
	res, err := bounce.Classify("550 5.1.1 The email account that you tried to reach does not exist.")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(res.Failure, res.Category, res.Retry, res.Suppression)
	// Output: permanent recipient_unknown no consider
}

func ExampleClassify_policy() {
	res, _ := bounce.Classify("550 5.7.1 Message rejected due to policy")
	fmt.Println(res.Failure, res.Category, res.Retry, res.Suppression)
	// Output: permanent policy no no
}

func ExampleClassify_unknown() {
	res, _ := bounce.Classify("550 Requested action not taken")
	fmt.Println(res.Failure, res.Category, res.Suppression)
	// Output: permanent unknown unknown
}

func ExampleNewReply() {
	var err error = &textproto.Error{Code: 550, Msg: "5.1.1 The email account that you tried to reach does\n5.1.1 not exist."}

	var te *textproto.Error
	if !errors.As(err, &te) {
		return
	}
	reply, err := bounce.NewReply(te.Code, te.Msg)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(reply)
	fmt.Println(bounce.ClassifyReply(reply, bounce.StageRCPT))
	// Output:
	// 550 5.1.1 The email account that you tried to reach does not exist.
	// permanent recipient_unknown from enhanced code 5.1.1; retry no; suppression consider
}

func ExampleClassifyReply() {
	reply, err := bounce.ParseReply("452 4.2.2 The recipient's inbox is out of storage space.")
	if err != nil {
		fmt.Println(err)
		return
	}
	res := bounce.ClassifyReply(reply, bounce.StageRCPT)
	fmt.Println(res)
	// Output: temporary mailbox_full from enhanced code 4.2.2; retry yes; suppression no
}

func ExampleClassifyReply_conflict() {
	reply, _ := bounce.ParseReply("550 4.2.2 Mailbox full")
	res := bounce.ClassifyReply(reply, bounce.StageUnknown)
	for _, c := range res.Conflicts {
		fmt.Println(c.Kind+":", c.Detail)
	}
	fmt.Println(res.Failure, res.Retry)
	// Output:
	// class_mismatch: reply code 550 has class 5, enhanced code 4.2.2 has class 4
	// permanent unknown
}

func ExampleParseStatus() {
	st, _ := bounce.ParseStatus("5.1.10")
	fmt.Println(st.Class(), st.Subject(), st.Detail(), st.Title())
	// Output: 5 1 10 Recipient address has null MX
}

func ExampleParseDSN() {
	msg := "MIME-Version: 1.0\r\n" +
		"Content-Type: multipart/report; report-type=delivery-status; boundary=b\r\n" +
		"\r\n" +
		"--b\r\nContent-Type: text/plain\r\n\r\nDelivery report.\r\n" +
		"--b\r\nContent-Type: message/delivery-status\r\n\r\n" +
		"Reporting-MTA: dns; relay.example.com\r\n" +
		"\r\n" +
		"Final-Recipient: rfc822; bob@example.net\r\n" +
		"Action: failed\r\n" +
		"Status: 5.1.1\r\n" +
		"Diagnostic-Code: smtp; 550 5.1.1 User unknown\r\n" +
		"\r\n" +
		"Final-Recipient: rfc822; carol@example.org\r\n" +
		"Action: delayed\r\n" +
		"Status: 4.4.1\r\n" +
		"\r\n" +
		"--b--\r\n"
	dsn, err := bounce.ParseDSN(strings.NewReader(msg))
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, rcpt := range dsn.Recipients {
		res := rcpt.Classify()
		fmt.Println(rcpt.FinalRecipient.Address, rcpt.Action, res.Failure, res.Category, res.Suppression)
	}
	// Output:
	// bob@example.net failed permanent recipient_unknown consider
	// carol@example.org delayed temporary server unknown
}
