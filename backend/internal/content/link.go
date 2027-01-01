package content

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"smart-campaign-composer/internal/validation"
)

// Codes of the problems with links. The value is the link.
const (
	codeUntrustedLink = "untrusted_link"
	codeInsecureLink  = "insecure_link"
	codeLinkVariable  = "link_variable"
)

// Sites are the only hosts that a message may link to. A subdomain may belong to
// somebody else, so it has to be listed too. Without any, no link is allowed.
type Sites []string

var siteName = regexp.MustCompile(`^` + label + `(\.` + label + `)+$`)

// ParseSites reads a list such as "magaza.example, magaza.com.tr".
func ParseSites(list string) (Sites, error) {
	var sites Sites
	for _, site := range strings.Split(list, ",") {
		site = strings.ToLower(strings.TrimSpace(site))
		if site == "" {
			continue
		}
		if !siteName.MatchString(site) {
			return nil, fmt.Errorf("%q must be the name of a site without https:// and path, such as magaza.example", site)
		}
		sites = append(sites, site)
	}
	return sites, nil
}

// placeholder stands for a variable while links are being searched.
const placeholder = "\uFFFC"

// label is one part of a host. Invisible characters belong to it, so that they
// cannot hide the real end of a host.
const label = `[\p{L}\p{M}\p{N}\p{Cf}_` + placeholder + `-]+`

// linkPattern finds what a phone or a mail program may turn into a link: an
// address with a scheme, or a bare host with an optional path. The first group
// is the scheme, the second one the user of an email address, the third one the
// bare host and the fourth one its path.
var linkPattern = regexp.MustCompile(
	`([A-Za-z][A-Za-z0-9+.-]*)://[^\s<>"]*` +
		`|([^\s/@<>"]+@)?(` + label + `(?:\.` + label + `)+)(?::\d+)?([/?#\\][^\s<>"]*)?`)

var (
	ipAddress = regexp.MustCompile(`^\d+\.\d+\.\d+\.\d+$`)
	// topLevel is how the last part of a host looks, unlike in 24.90 or A.Ş.
	// Whether it exists is not checked: new ones appear all the time. Invisible
	// characters and variables do not make it harmless.
	topLevel = regexp.MustCompile(`^[\p{M}\p{Cf}]*(?:\p{L}[\p{M}\p{Cf}]*){2,}$|^(?i:xn--)|` + placeholder)
	// otherDots are read as a dot in a host by browsers.
	otherDots = strings.NewReplacer("\u3002", ".", "\uFF0E", ".", "\uFF61", ".")
)

// Link is an address in a text.
type Link struct {
	// Text is the link as it was written.
	Text   string
	scheme string
	host   string
	// bare links have neither a scheme nor a path, like a missing space
	// after a full stop.
	bare bool
}

// FindLinks returns the links in a text that may contain variables. Email
// addresses are none.
func FindLinks(text string) []Link {
	variables := variable.FindAllString(text, -1)
	text = otherDots.Replace(variable.ReplaceAllLiteralString(text, placeholder))

	var links []Link
	for _, at := range linkPattern.FindAllStringSubmatchIndex(text, -1) {
		part := func(group int) string {
			if at[2*group] < 0 {
				return ""
			}
			return text[at[2*group]:at[2*group+1]]
		}
		scheme, user, host, path := part(1), part(2), part(3), part(4)
		if scheme != "" {
			host = hostOf(strings.TrimPrefix(part(0), scheme+"://"))
		} else if user != "" && path == "" || !looksLikeHost(host) {
			continue
		}
		link := Link{scheme: strings.ToLower(scheme), host: strings.ToLower(user + host), bare: scheme == "" && path == ""}
		link.Text = restore(strings.TrimRight(part(0), ".,;:!?…)]'’”"), variables[strings.Count(text[:at[0]], placeholder):])
		links = append(links, link)
	}
	return links
}

// hostOf keeps a user name, such as in https://magaza.example@other.example.
// No trusted site contains one.
func hostOf(address string) string {
	if end := strings.IndexAny(address, `/?#\`); end >= 0 {
		address = address[:end]
	}
	host, port, found := strings.Cut(address, ":")
	if found && strings.Trim(port, "0123456789") != "" {
		return address
	}
	return strings.TrimRight(host, ".,;!?…)]'’”")
}

func looksLikeHost(host string) bool {
	return ipAddress.MatchString(host) || topLevel.MatchString(host[strings.LastIndex(host, ".")+1:])
}

// restore puts the variables back that the placeholders stand for.
func restore(text string, variables []string) string {
	for _, name := range variables {
		text = strings.Replace(text, placeholder, name, 1)
	}
	return text
}

// Trust reports whether a message may contain the link.
func (s Sites) Trust(link Link) bool { return s.problemWith(link) == "" }

// TrustAll reports whether a message may contain every link of the text.
func (s Sites) TrustAll(text string) bool {
	return !slices.ContainsFunc(FindLinks(text), func(link Link) bool { return !s.Trust(link) })
}

func (s Sites) problemWith(link Link) string {
	switch {
	case !link.bare && strings.Contains(link.Text, "{{"):
		// It would tell the site, and everyone who logs the address, who the customer is.
		return codeLinkVariable
	case !slices.Contains(s, link.host) || strings.Contains(link.Text, `\`):
		return codeUntrustedLink
	case link.scheme == "http" || link.scheme == "":
		// Without a scheme, the phone decides, and it may choose http.
		return codeInsecureLink
	case link.scheme != "https":
		return codeUntrustedLink
	default:
		return ""
	}
}

func (s Sites) check(problems *validation.Problems, path, text string) {
	for _, link := range FindLinks(text) {
		if code := s.problemWith(link); code != "" {
			problems.AddCoded(path, code, link.Text, "contains a link that is not allowed: %s", link.Text)
		}
	}
}

// SameTarget compares links without their scheme, which a brief may leave out.
func (l Link) SameTarget(other Link) bool { return l.target() == other.target() }

func (l Link) target() string {
	_, rest, found := strings.Cut(l.Text, "://")
	if !found {
		rest = l.Text
	}
	// Only the host ignores upper and lower case.
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		end = len(rest)
	}
	return strings.ToLower(rest[:end]) + strings.TrimRight(rest[end:], "/")
}
