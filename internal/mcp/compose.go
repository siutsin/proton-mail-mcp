package mcp

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/siutsin/proton-mail-mcp/internal/message"
)

const (
	maxRecipients = 50
	maxQuote      = 64 << 10
	// Bridge is silent while it sends. It can wait 90 seconds for a duplicate.
	smtpTimeout = 4 * time.Minute
)

var (
	// No "?", because replaced bytes and encoded words must not pass.
	addressRE   = regexp.MustCompile("^[A-Za-z0-9.!#$%&'*+/=^_`{|}~-]+@[A-Za-z0-9-]+(\\.[A-Za-z0-9-]+)*$")
	domainRE    = regexp.MustCompile(`^@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*$`)
	messageIDRE = regexp.MustCompile(`<[!-;=?-~]+@[!-;=?-~]+>`)
	errAddress  = userError("an address is not valid, use plain addresses such as a@example.com")
	errUnknown  = userError("send result unknown, check Sent before a retry")
)

type outgoing struct {
	to, cc, bcc           []string
	subject, body         string
	inReplyTo, references string
	files                 []message.File
}

func (o outgoing) recipients() []string { return slices.Concat(o.to, o.cc, o.bcc) }

// ValidAddress reports if the value is a plain address such as a@example.com.
func ValidAddress(value string) bool { return addressRE.MatchString(value) }

// parseAddresses returns the bare addresses of a header value.
func parseAddresses(value string) ([]string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	list, err := message.ParseAddressList(value)
	if err != nil {
		return nil, errAddress
	}
	var out []string
	for _, item := range list {
		if !ValidAddress(item.Address) {
			return nil, errAddress
		}
		out = append(out, item.Address)
	}
	return out, nil
}

// ParseSendTo reads the allowed recipients: addresses, @domain entries or "*".
func ParseSendTo(value string) ([]string, error) {
	var out []string
	for entry := range strings.SplitSeq(value, ",") {
		entry = strings.ToLower(strings.TrimSpace(entry))
		if entry == "" {
			continue
		}
		if entry != "*" && !domainRE.MatchString(entry) && !addressRE.MatchString(entry) {
			return nil, fmt.Errorf("entry %d is not an address, an @domain or *", len(out)+1)
		}
		out = append(out, entry)
	}
	return out, nil
}

func (s *Server) allowed(address string) bool {
	address = strings.ToLower(address)
	return slices.ContainsFunc(s.cfg.SendTo, func(entry string) bool {
		return entry == "*" || entry == address || entry[0] == '@' && strings.HasSuffix(address, entry)
	})
}

// without returns the addresses that are not in drop, each one once.
func without(list []string, drop ...string) []string {
	var out []string
	for _, address := range list {
		same := func(other string) bool { return strings.EqualFold(address, other) }
		if !slices.ContainsFunc(drop, same) && !slices.ContainsFunc(out, same) {
			out = append(out, address)
		}
	}
	return out
}

// compose reads the arguments that create_draft and send_message share.
func (s *Server) compose(ctx context.Context, args arguments) (outgoing, error) {
	out := outgoing{subject: message.CleanField(args.text("subject"), 500), body: args.text("body")}
	var err error
	for key, list := range map[string]*[]string{"to": &out.to, "cc": &out.cc, "bcc": &out.bcc} {
		if *list, err = parseAddresses(strings.Join(args.list(key), ", ")); err != nil {
			return out, err
		}
	}
	if out.files, err = args.files(); err != nil {
		return out, err
	}
	all, _, err := args.flag("reply_all")
	if err != nil {
		return out, err
	}
	reply, forward := args.text("reply_to_id"), args.text("forward_id")
	switch {
	case reply != "" && forward != "", all && reply == "":
		return out, errInvalid
	case reply != "":
		err = s.reply(ctx, reply, all, &out)
	case forward != "":
		err = s.forward(ctx, forward, &out)
	}
	if err != nil {
		return out, err
	}
	out.to = without(out.to)
	out.cc = without(out.cc, out.to...)
	out.bcc = without(out.bcc, slices.Concat(out.to, out.cc)...)
	if len(out.recipients()) > maxRecipients {
		return out, userError("too many recipients")
	}
	return out, nil
}

// original reads the message that a reply or a forward refers to.
func (s *Server) original(ctx context.Context, id, section string) (fetched, error) {
	imap, uids, err := s.openIDs(ctx, []string{id}, false)
	if err != nil {
		return fetched{}, err
	}
	defer imap.close()
	rows, err := imap.fetch(uids, "RFC822.SIZE", "RFC822.SIZE ")
	if err != nil {
		return fetched{}, err
	}
	if len(rows) > 0 && section == "[]" && rows[0].size > maxLiteral {
		return fetched{}, userError("message too large to forward")
	}
	if rows, err = imap.fetchBody(uids, section); err != nil {
		return fetched{}, err
	}
	if len(rows) == 0 {
		return fetched{}, errMissing
	}
	return rows[0], nil
}

func (s *Server) reply(ctx context.Context, id string, all bool, out *outgoing) error {
	row, err := s.original(ctx, id, wholeMessage)
	if err != nil {
		return err
	}
	if row.has(`\Draft`) {
		// Bridge deletes a draft that a sent message refers to.
		return userError("cannot reply to a draft")
	}
	raw := row.literals[0]
	header := message.Header(raw)
	if len(out.to) == 0 {
		if out.to, err = s.replyTarget(header); err != nil {
			return err
		}
	}
	if all {
		to, toErr := parseAddresses(header["to"])
		cc, ccErr := parseAddresses(header["cc"])
		if toErr != nil || ccErr != nil {
			return userError("cannot read all recipients, reply without reply_all and give to and cc")
		}
		out.cc = without(slices.Concat(out.cc, to, cc), s.cfg.User)
	}
	out.inReplyTo = strings.Join(messageIDs(header["message-id"], 1), " ")
	out.references = strings.Join(append(messageIDs(header["references"], 20), messageIDs(header["message-id"], 1)...), " ")
	sender, subject, date := message.Summary(raw)
	out.subject = cmp.Or(out.subject, prefixed("Re: ", subject))
	quoted := strings.ReplaceAll(quote64K(raw), "\n", "\n> ")
	out.body += "\n\nOn " + date + ", " + sender + " wrote:\n> " + quoted
	return nil
}

// replyTarget returns Reply-To, or else From. A reply to sent mail goes to the
// same people.
func (s *Server) replyTarget(header map[string]string) ([]string, error) {
	from, fromErr := parseAddresses(header["from"])
	own := len(from) > 0 && len(without(from, s.cfg.User)) == 0
	key := "reply-to"
	if own {
		key = "to"
	}
	target, err := parseAddresses(header[key])
	if err == nil && len(target) == 0 && !own {
		target, err = from, fromErr
	}
	if err != nil || len(target) == 0 {
		return nil, userError("cannot read the address of the sender, give to")
	}
	return target, nil
}

func (s *Server) forward(ctx context.Context, id string, out *outgoing) error {
	row, err := s.original(ctx, id, "[]")
	if err != nil {
		return err
	}
	raw := row.literals[0]
	sender, subject, date := message.Summary(raw)
	out.subject = cmp.Or(out.subject, prefixed("Fwd: ", subject))
	out.body += "\n\n---------- Forwarded message ----------\nFrom: " + sender + "\nDate: " + date +
		"\nSubject: " + subject + "\nTo: " + message.AddressHeader(raw, "to", maxHeader) + "\n\n" + quote64K(raw)
	out.files = append(out.files, message.Files(raw)...)
	return nil
}

func quote64K(raw []byte) string {
	body := strings.TrimSpace(message.PlainBody(raw))
	if len(body) > maxQuote {
		body = strings.ToValidUTF8(body[:maxQuote], "") + "\n[truncated]"
	}
	return body
}

func prefixed(prefix, subject string) string {
	if len(subject) >= len(prefix) && strings.EqualFold(subject[:len(prefix)], prefix) {
		return subject
	}
	return prefix + subject
}

// messageIDs returns the last valid ids. Bridge treats an internal id as an
// order to delete that draft, so they are dropped.
func messageIDs(value string, limit int) []string {
	ids := slices.DeleteFunc(messageIDRE.FindAllString(value, -1), func(id string) bool {
		return strings.Contains(strings.ToLower(id), "protonmail.internalid") || len(id) > 500
	})
	return ids[max(0, len(ids)-limit):]
}

// addressList quotes a local part such as "a..b", which some old addresses have.
func addressList(list []string) string {
	out := make([]string, len(list))
	for i, address := range list {
		out[i] = (&mail.Address{Address: address}).String()
	}
	return strings.Join(out, ",\r\n ")
}

// build returns the message as RFC 5322 text. Bcc is not in it.
func (s *Server) build(o outgoing) ([]byte, error) {
	var out bytes.Buffer
	line := func(name, value string) {
		if value != "" {
			fmt.Fprintf(&out, "%s: %s\r\n", name, value)
		}
	}
	id := make([]byte, 16)
	_, _ = rand.Read(id) // crypto/rand.Read never returns an error.
	line("From", (&mail.Address{Name: s.cfg.FromName, Address: s.cfg.User}).String())
	line("To", addressList(o.to))
	line("Cc", addressList(o.cc))
	line("Subject", strings.ReplaceAll(mime.BEncoding.Encode("utf-8", o.subject), "?= =?", "?=\r\n =?"))
	line("Date", time.Now().UTC().Format(time.RFC1123Z))
	line("Message-ID", "<"+hex.EncodeToString(id)+s.cfg.User[strings.LastIndex(s.cfg.User, "@"):]+">")
	line("In-Reply-To", o.inReplyTo)
	line("References", strings.ReplaceAll(o.references, " ", "\r\n "))
	line("MIME-Version", "1.0")

	text := textproto.MIMEHeader{
		"Content-Type":              {"text/plain; charset=utf-8"},
		"Content-Transfer-Encoding": {"quoted-printable"},
	}
	if len(o.files) == 0 {
		line("Content-Type", text.Get("Content-Type"))
		line("Content-Transfer-Encoding", text.Get("Content-Transfer-Encoding"))
		out.WriteString("\r\n")
		err := writeText(&out, o.body)
		return out.Bytes(), err
	}
	parts := multipart.NewWriter(&out)
	line("Content-Type", "multipart/mixed; boundary="+parts.Boundary())
	out.WriteString("\r\n")
	w, err := parts.CreatePart(text)
	if err != nil {
		return nil, err
	}
	if err = writeText(w, o.body); err != nil {
		return nil, err
	}
	for _, f := range o.files {
		if err = writeFile(parts, f); err != nil {
			return nil, err
		}
	}
	err = parts.Close()
	return out.Bytes(), err
}

func writeText(w io.Writer, body string) error {
	qp := quotedprintable.NewWriter(w)
	if _, err := io.WriteString(qp, strings.ReplaceAll(body, "\r\n", "\n")); err != nil {
		return err
	}
	return qp.Close()
}

func writeFile(parts *multipart.Writer, f message.File) error {
	media, params := message.ParseMedia(f.ContentType)
	fields := map[string]string{"name": f.Name}
	if params["charset"] != "" {
		fields["charset"] = params["charset"]
	}
	contentType := ""
	if !strings.HasPrefix(media, "multipart/") {
		contentType = mime.FormatMediaType(media, fields)
	}
	w, err := parts.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {cmp.Or(contentType, "application/octet-stream")},
		"Content-Disposition":       {mime.FormatMediaType("attachment", map[string]string{"filename": f.Name})},
		"Content-Transfer-Encoding": {"base64"},
	})
	if err != nil {
		return err
	}
	const width = 57 // Bytes in a line of 76 characters.
	line := make([]byte, 0, 78)
	for chunk := range slices.Chunk(f.Data, width) {
		line = append(base64.StdEncoding.AppendEncode(line[:0], chunk), "\r\n"...)
		if _, err := w.Write(line); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) createDraft(ctx context.Context, args arguments) (result, error) {
	if len(args.list("bcc")) > 0 {
		return result{}, userError("drafts take no bcc")
	}
	out, err := s.compose(ctx, args)
	res := result{recipients: out.recipients(), folder: drafts, n: 1}
	if err != nil {
		return res, err
	}
	message, err := s.build(out)
	if err != nil {
		return res, err
	}
	imap, err := s.connect(ctx)
	if err != nil {
		return res, err
	}
	defer imap.close()
	res.text = "Draft saved.\n" + fence(describe(out))
	return res, imap.appendDraft(message)
}

func (s *Server) sendMessage(ctx context.Context, args arguments) (result, error) {
	out, err := s.compose(ctx, args)
	res := result{recipients: out.recipients(), n: 1}
	if err != nil {
		return res, err
	}
	if len(res.recipients) == 0 {
		return res, userError("no recipient")
	}
	for _, address := range res.recipients {
		if !s.allowed(address) {
			return res, userError("a recipient is not allowed by SEND_TO, nothing was sent")
		}
	}
	message, err := s.build(out)
	if err != nil {
		return res, err
	}
	if !allow(&s.sends, time.Hour, sendsPerHour, 1) {
		return res, errHourly
	}
	res.text = "Sent.\n" + fence(describe(out))
	return res, s.smtp(ctx, res.recipients, message)
}

func describe(o outgoing) string {
	return fmt.Sprintf("To: %s\nCc: %s\nBcc: %s\nSubject: %s\nAttachments: %d", strings.Join(o.to, ", "),
		strings.Join(o.cc, ", "), strings.Join(o.bcc, ", "), o.subject, len(o.files))
}

// smtp gives the message to Bridge. Its errors hold no server text, because
// that text can hold addresses.
func (s *Server) smtp(ctx context.Context, to []string, message []byte) error {
	dialer := net.Dialer{Timeout: 30 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", s.cfg.SMTPAddr)
	if err != nil {
		return err
	}
	if err = conn.SetDeadline(time.Now().Add(smtpTimeout)); err != nil {
		return errors.Join(err, conn.Close())
	}
	const host = "127.0.0.1"
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return errors.Join(smtpError(err), conn.Close())
	}
	defer func() {
		_ = client.Close() //nolint:errcheck // The result is already known.
	}()
	if err = client.StartTLS(s.cfg.tls()); err != nil {
		return smtpError(err)
	}
	if err = client.Auth(smtp.PlainAuth("", s.cfg.User, s.cfg.Password, host)); err != nil {
		return smtpError(err)
	}
	if err = client.Mail(s.cfg.User); err != nil {
		return smtpError(err)
	}
	for _, address := range to {
		if err = client.Rcpt(address); err != nil {
			return smtpError(err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return smtpError(err)
	}
	if _, err = w.Write(message); err != nil {
		return errUnknown
	}
	if err = w.Close(); err != nil {
		return errUnknown // Bridge also refuses when it lost the answer of Proton.
	}
	return nil
}

func smtpError(err error) error {
	if reply, ok := errors.AsType[*textproto.Error](err); ok {
		return userError(fmt.Sprintf("Bridge refused the message, nothing was sent (code %d)", reply.Code))
	}
	return err
}
