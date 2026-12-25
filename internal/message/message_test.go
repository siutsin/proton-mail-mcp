package message

import (
	"slices"
	"strings"
	"testing"
	"time"
)

const maxFetch = 512 << 10 // The most bytes of a message that package mcp reads.

func TestAttachments(t *testing.T) {
	for name, tc := range map[string]struct {
		structure string
		want      []string
	}{
		"plain body": {`("text" "plain" ("charset" "utf-8") NIL NIL "7BIT" 20 2 NIL NIL NIL NIL)`, nil},
		"text file": {`("text" "plain" NIL NIL NIL "7BIT" 12 1 NIL ("attachment" ("filename" "notes.txt")) NIL NIL)`,
			[]string{"notes.txt | text/plain | 12 bytes | part 1"}},
		"no name": {`("text" "html" NIL NIL NIL "7BIT" 12 1 NIL ("attachment" ()) NIL NIL)`,
			[]string{"(unnamed) | text/html | 12 bytes | part 1"}},
		"path and escaped newline": {`("image" "png" ("name" "../a\nb.png") NIL NIL "BASE64" 9)`,
			[]string{"a b.png | image/png | 9 bytes | part 1"}},
		"attached message": {`("message" "rfc822" NIL NIL NIL "7BIT" 50 (NIL "s" NIL) ("image" "png" ("name" "in.png") NIL NIL "7BIT" 1) 3 NIL ("attachment" ("filename" "fw.eml")))`,
			[]string{"fw.eml | message/rfc822 | 50 bytes | part 1"}},
		"attached message with parts": {`(("text" "plain" NIL NIL NIL "7BIT" 1 1) ((("text" "plain" NIL NIL NIL "7BIT" 1 1)("image" "png" ("name" "in.png") NIL NIL "7BIT" 1) "rfc822" ("name" "fw.eml") NIL NIL NIL) ("image" "png" ("name" "b.png") NIL NIL "BASE64" 2) "mixed" NIL) "mixed" NIL)`,
			[]string{"fw.eml | message/rfc822 | 0 bytes | part 2.1", "b.png | image/png | 2 bytes | part 2.2"}},
	} {
		t.Run(name, func(t *testing.T) {
			node, err := parseStructure(tc.structure + " UID 7)")
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, a := range attachments(node, "", nil) {
				got = append(got, a.String())
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
	for name, bad := range map[string]string{
		"deep":     strings.Repeat("(", 30) + strings.Repeat(")", 30),
		"large":    "(" + strings.Repeat("x", 70000) + ")",
		"unclosed": `("a"`,
		"empty":    "",
	} {
		if _, err := parseStructure(bad); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestPlainBody(t *testing.T) {
	long := strings.Repeat("a", 5000)
	for name, tc := range map[string]struct{ raw, want string }{
		"no headers match":    {"X: y\r\n\r\nhi\r\nthere", "hi\nthere"},
		"html":                {"Content-Type: text/html\n\n<script>alert(1)</script><p>hi &amp; bye</p>", " hi & bye "},
		"plain before html":   {"Content-Type: multipart/alternative; boundary=\"a b\"\n\n--a b\nContent-Type: text/html\n\n<p>h</p>\n--a b\n\np\n--a b--\n", "p"},
		"cut in base64":       {"Content-Type: multipart/mixed; boundary=b\n\n--b\n\nbody\n--b\nContent-Type: text/plain\nContent-Transfer-Encoding: base64\n\naGVsbG8gd29ybG", "body\nhello worl"},
		"quoted-printable":    {"Content-Transfer-Encoding: quoted-printable\n\n=E2=82=AC a=zz " + long + "=\nend\x01", "€ a=zz " + long + "end\x01"},
		"base64 padded twice": {"Content-Transfer-Encoding: base64\n\n5L2g5aW9IQ==\n5LiW55WM", "你好!世界"},
		"empty plain part":    {"Content-Type: multipart/alternative; boundary=b\n\n--b\n\n \n--b\nContent-Type: text/html\n\n<p>code</p>\n--b--", " code "},
		"part without blank":  {"Content-Type: multipart/mixed; boundary=b\n\n--b\nContent-Type: text/plain\nHello there\n\nsecond\n--b--", "Hello there\n\nsecond"},
		"cp936":               {"Content-Type: text/plain; charset=cp936\n\n\xc4\xe3\xba\xc3", "你好"},
		"hz-gb-2312":          {"Content-Type: text/plain; charset=HZ-GB-2312\n\n~{Dc:C~}", "你好"},
		"windows-1252":        {"Content-Type: text/plain; charset=windows-1252\n\n\x80 \xe9", "€ é"},
		"gb2312":              {"Content-Type: text/plain; charset=gb2312\nContent-Transfer-Encoding: base64\n\nxOO6ww==", "你好"},
		"big5":                {"Content-Type: text/plain; charset=\"Big5\"\n\n\xa7\x41\xa6\x6e", "你好"},
		"shift-jis":           {"Content-Type: text/plain; charset=Shift_JIS\n\n\x93\xfa\x96\x7b", "日本"},
		"iso-2022-jp":         {"Content-Type: text/plain; charset=iso-2022-jp\n\n\x1b$BF|K\\\x1b(B", "日本"},
		"euc-jp":              {"Content-Type: text/plain; charset=euc-jp\n\n\xc6\xfc\xcb\xdc", "日本"},
		"unknown charset":     {"Content-Type: text/plain; charset=x-none\n\nabc", "[unsupported charset x-none]\nabc"},
		"inline message":      {"Content-Type: message/rfc822\n\nSubject: in\n\ninner", "inner"},
		"only attachment":     {"Content-Disposition: attachment; filename=a.txt\n\nsecret", "(no plain text body)"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := PlainBody([]byte(tc.raw)); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
	bomb := strings.Repeat("Content-Type: message/rfc822\n\n", 10000)
	if got := PlainBody([]byte(bomb)); !strings.Contains(got, "[nested parts omitted]") {
		t.Errorf("got %q", got)
	}
}

func TestSummary(t *testing.T) {
	for name, tc := range map[string]struct{ raw, from, subject string }{
		"control byte":      {"Subject: a\x1bb\rc\r\nFrom: x@y.z\r\n", "x@y.z", "a b c"},
		"malformed line":    {"Subject: a\r\ngarbage\r\nFrom: x@y.z\r\n", "x@y.z", "a"},
		"folded":            {"Subject: a\r\n b\r\nFrom: x@y.z", "x@y.z", "a b"},
		"encoded newline":   {"Subject: =?utf-8?q?a=0AFrom:_evil?=\r\nFrom: x@y.z\r\n", "x@y.z", "a From: evil"},
		"windows-1252 word": {"Subject: =?windows-1252?q?=80?=\r\n", "", "€"},
		"gb2312 word":       {"Subject: =?gb2312?b?xOO6ww==?=\r\n", "", "你好"},
		"iso-2022-jp word":  {"Subject: =?ISO-2022-JP?B?GyRCRnxLXBsoQg==?=\r\n", "", "日本"},
		"split character":   {"Subject: Re: =?gb2312?B?xOO6?= =?gb2312?B?w8rAvec=?= ok\r\n", "", "Re: 你好世界 ok"},
		"missing padding":   {"Subject: =?utf-8?B?5L2g5aW9IQ?=\r\n", "", "你好!"},
		"language suffix":   {"Subject: =?utf-8*zh?Q?a_=E4=BD=A0?=\r\n", "", "a 你"},
		"one unknown word":  {"Subject: =?x-none?q?a?= =?utf-8?q?b?=\r\n", "", "=?x-none?q?a?=b"},
		"unknown charset":   {"Subject: =?x-none?b?xOM=?=\r\n", "", "=?x-none?b?xOM=?="},
	} {
		t.Run(name, func(t *testing.T) {
			from, subject, _ := Summary([]byte(tc.raw))
			if from != tc.from || subject != tc.subject {
				t.Errorf("got %q, %q", from, subject)
			}
		})
	}
}

func TestCutHeaderShowsNoName(t *testing.T) {
	name, spaces := `From: "boss@example.com"`, strings.Repeat(" ", maxPeek)
	for raw, want := range map[string]string{
		"Subject: a\r\n" + (name + spaces)[:maxPeek]:                    noAddress,
		"Subject: a\r\n" + name + "\r\n" + spaces:                       noAddress,
		"Subject: a" + spaces:                                           noAddress,
		"Subject: a" + spaces + "\r\nFro":                               noAddress,
		"Subject: a" + spaces + "\r\n\r\n":                              "",
		name + " <x@evil.test>\r\nSubject: a" + spaces:                  `"boss@example.com" <x@evil.test>`,
		name + " <x@evil.test>\r\n\r\n" + spaces + "\r\nFrom: the body": `"boss@example.com" <x@evil.test>`,
	} {
		if from, _, _ := Summary([]byte(raw)); from != want {
			t.Errorf("%.40q: got %.60q, want %q", raw, from, want)
		}
	}
}

func TestHostileMailIsFast(t *testing.T) {
	started := time.Now()
	PlainBody([]byte("Content-Type: text/html\n\n" + strings.Repeat("<script <style></style>", maxFetch/23)))
	Summary([]byte("Subject: x\n" + strings.Repeat(" \n", maxFetch/2)))
	CleanField(strings.Repeat("=?gb2312?B?xOO6?= ", maxFetch/18), 300)
	for _, part := range []string{"a ", "a@b.test,", "(", "=?utf-8?q?a?= ", `"a" `, "<"} {
		addressLine(strings.Repeat(part, maxFetch/len(part)), 300)
	}
	if took := time.Since(started); took > 5*time.Second {
		t.Errorf("took %v", took)
	}
}
