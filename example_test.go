package bounce_test

import (
	"fmt"

	"github.com/ehloguild/bounce"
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
