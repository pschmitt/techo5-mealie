package mealie

import (
	"html"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// The pictures in a step's text. Mealie's editor puts one in as an <img> tag whose src is a path on the
// server; one typed as markdown is read as well.

// MaxStepPictures is the most pictures of one step that are shown.
const MaxStepPictures = 4

// mediaPath is where Mealie serves its files, without asking for the token.
const mediaPath = "/api/media/"

var (
	stepImage = regexp.MustCompile(`(?i)<img\s[^>]*>|!\[[^\]]*\]\([^)]*\)`)
	imageSrc  = regexp.MustCompile(`(?i)\ssrc\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	mdSrc     = regexp.MustCompile(`\]\(\s*<?([^\s>)]+)`)
)

// source is the address in a match of stepImage, "" for none.
func source(image string) string {
	src := ""
	if strings.HasPrefix(image, "!") {
		if m := mdSrc.FindStringSubmatch(image); m != nil {
			src = m[1]
		}
	} else if m := imageSrc.FindStringSubmatch(image); m != nil {
		src = m[1] + m[2]
	}
	return strings.TrimSpace(html.UnescapeString(src))
}

// withoutPictures is a step's text without the pictures of Mealie's own, whose alternative words (a file's
// name, mostly) say nothing beside the picture. Another picture's stay: it is not shown.
func withoutPictures(text string) string {
	return stepImage.ReplaceAllStringFunc(text, func(image string) string {
		if strings.Contains(source(image), mediaPath) {
			return ""
		}
		return image
	})
}

// StepPictures is where the pictures in a step's text are, in its order, each once and at most
// MaxStepPictures. Only a picture this server keeps is one (mediaURL).
func (c Client) StepPictures(s Step) []string {
	var out []string
	for _, image := range stepImage.FindAllString(s.Text, -1) {
		u, ok := c.mediaURL(source(image))
		if ok && !slices.Contains(out, u) {
			out = append(out, u)
		}
		if len(out) == MaxStepPictures {
			break
		}
	}
	return out
}

// mediaURL is the whole address of src, as a step's text has it, when it is one of the server's own media
// files. A recipe's text can come from any website, and the add-on talks to the Mealie server and nothing
// else, so an address on another host, or elsewhere on this one, is none.
func (c Client) mediaURL(src string) (string, bool) {
	base, err := url.Parse(strings.TrimRight(c.URL, "/"))
	if err != nil || base.Host == "" || src == "" || strings.Contains(src, "\\") {
		return "", false
	}
	u, err := url.Parse(src)
	if err != nil || u.Opaque != "" || u.User != nil {
		return "", false
	}
	// Looked at before the address is resolved, which would take the dots out, and decoded, so an
	// escaped one is seen too.
	for _, part := range strings.Split(u.Path, "/") {
		if part == "." || part == ".." {
			return "", false
		}
	}
	if u.Scheme == "" && u.Host == "" && strings.HasPrefix(u.Path, mediaPath) {
		// Mealie writes the path without the sub-path a reverse proxy serves it under.
		u.Path, u.RawPath = base.Path+u.Path, ""
	}
	u = base.ResolveReference(u)
	if !strings.EqualFold(u.Scheme, base.Scheme) || !strings.EqualFold(u.Host, base.Host) ||
		!strings.HasPrefix(u.Path, base.Path+mediaPath) {
		return "", false
	}
	u.Fragment, u.RawFragment = "", ""
	return u.String(), true
}
