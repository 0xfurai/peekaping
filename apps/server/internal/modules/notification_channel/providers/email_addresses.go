package providers

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode"
)

// The web form used to fill CC and BCC with these as real values (smtpDefaultValues), and most saved
// channels have them. Nobody chose them, so a channel whose CC or BCC is exactly one of them has
// none.
const (
	formPlaceholderCC  = "cc@example.com"
	formPlaceholderBCC = "bcc@example.com"
)

var errAddressLineBreak = errors.New("an address has a line break")

// emailAddresses are the addresses of an email, read from the config
type emailAddresses struct {
	from        *mail.Address
	to, cc, bcc []*mail.Address
	// skippedCC and skippedBCC count the entries that did not parse and were left out
	skippedCC, skippedBCC int
}

// parseEmailAddresses reads the config's addresses. From and To are strict: one that is empty, has
// a line break or does not parse is an error, so that the channel does not send nowhere or add a
// header. CC and BCC are lenient about an entry that does not parse, which they leave out; a line
// break is still an error.
func parseEmailAddresses(cfg *EmailConfig) (emailAddresses, error) {
	var a emailAddresses
	var err error
	if a.from, err = parseEmailAddress(cfg.SMTPFrom); err != nil {
		return a, fmt.Errorf("the From address is not valid: %w", err)
	}
	if a.to, _, err = parseEmailAddressList(cfg.SMTPTo, false); err != nil {
		return a, fmt.Errorf("the To addresses are not valid: %w", err)
	}
	if len(a.to) == 0 {
		return a, errors.New("the To addresses are empty")
	}
	if a.cc, a.skippedCC, err = parseEmailAddressList(withoutPlaceholder(cfg.SMTPCC, formPlaceholderCC), true); err != nil {
		return a, fmt.Errorf("the CC addresses are not valid: %w", err)
	}
	if a.bcc, a.skippedBCC, err = parseEmailAddressList(withoutPlaceholder(cfg.SMTPBCC, formPlaceholderBCC), true); err != nil {
		return a, fmt.Errorf("the BCC addresses are not valid: %w", err)
	}
	return a, nil
}

// withoutPlaceholder gives no addresses when value is exactly the form's placeholder
func withoutPlaceholder(value, placeholder string) string {
	if strings.TrimSpace(value) == placeholder {
		return ""
	}
	return value
}

// recipients are the addresses of the SMTP session's RCPT TO: To, CC and BCC, each once (an address
// is the same address in any case)
func (a emailAddresses) recipients() []string {
	var recipients []string
	seen := map[string]bool{}
	for _, list := range [][]*mail.Address{a.to, a.cc, a.bcc} {
		for _, address := range list {
			key := strings.ToLower(address.Address)
			if !seen[key] {
				seen[key] = true
				recipients = append(recipients, address.Address)
			}
		}
	}
	return recipients
}

// parseEmailAddress reads one address. A line break in it is refused, as is an empty address, so
// that no config can add a header or send to nobody. An address that the parser refuses but that is
// a plain word, such as root for a relay on the same host, is used as it is: it worked before the
// channel parsed addresses.
func parseEmailAddress(value string) (*mail.Address, error) {
	if strings.ContainsAny(value, "\r\n") {
		return nil, errAddressLineBreak
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, errors.New("an address is empty")
	}
	address, err := mail.ParseAddress(value)
	if err != nil && isPlainWord(value) {
		return &mail.Address{Address: value}, nil
	}
	return address, err
}

// isPlainWord is whether value has no whitespace, control character, angle bracket or comma
func isPlainWord(value string) bool {
	return !strings.ContainsFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || r == '<' || r == '>' || r == ','
	})
}

// parseEmailAddressList reads addresses that are separated by commas. A comma inside a quoted name
// is part of the name, so the whole list is read first; when that fails, the entries are read one
// by one, and an empty entry, such as the one a trailing comma leaves, is skipped. An entry that
// does not parse is an error, or with lenient is left out and counted.
func parseEmailAddressList(value string, lenient bool) (list []*mail.Address, skipped int, err error) {
	if strings.ContainsAny(value, "\r\n") {
		return nil, 0, errAddressLineBreak
	}
	if whole, err := mail.ParseAddressList(value); err == nil {
		return whole, 0, nil
	}
	for _, entry := range strings.Split(value, ",") {
		if strings.TrimSpace(entry) == "" {
			continue
		}
		address, err := parseEmailAddress(entry)
		switch {
		case err == nil:
			list = append(list, address)
		case lenient:
			skipped++
		default:
			return nil, 0, err
		}
	}
	return list, skipped, nil
}
