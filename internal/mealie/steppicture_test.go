package mealie

import (
	"slices"
	"testing"
)

func TestStepPictures(t *testing.T) {
	const a = "/api/media/recipes/id-1/assets/a.jpg"
	root, sub := Client{URL: "https://m.example.com"}, Client{URL: "https://m.example.com/meals"}
	for _, c := range []struct {
		name string
		cl   Client
		text string
		want []string
	}{
		{"mealie's own tag", root, `Mix. <img src="` + a + `" height="100%" width="60%"/>`, []string{"https://m.example.com" + a}},
		{"single quotes, capitals", root, `<IMG alt='x' SRC='` + a + `'>`, []string{"https://m.example.com" + a}},
		{"markdown with a title", root, `![one](` + a + ` "One")`, []string{"https://m.example.com" + a}},
		{"escaped", root, `<img src="` + a + `?a=1&amp;b=2">`, []string{"https://m.example.com" + a + "?a=1&b=2"}},
		{"a space in the name", root, `<img src="/api/media/recipes/id-1/assets/my pan.jpg">`, []string{"https://m.example.com/api/media/recipes/id-1/assets/my%20pan.jpg"}},
		{"in order, each once", root, `![b](/api/media/b.png)<img src="` + a + `"><img src="/api/media/b.png">`, []string{"https://m.example.com/api/media/b.png", "https://m.example.com" + a}},
		{"absolute, the same server", root, `<img src="https://M.example.com` + a + `">`, []string{"https://M.example.com" + a}},
		{"under a sub-path", sub, `<img src="` + a + `">`, []string{"https://m.example.com/meals" + a}},
		{"the sub-path written out", sub, `<img src="/meals` + a + `">`, []string{"https://m.example.com/meals" + a}},
		{"most", root, `![](/api/media/1)![](/api/media/2)![](/api/media/3)![](/api/media/4)![](/api/media/5)`,
			[]string{"https://m.example.com/api/media/1", "https://m.example.com/api/media/2", "https://m.example.com/api/media/3", "https://m.example.com/api/media/4"}},
		{"another host", root, `<img src="https://example.org` + a + `">`, nil},
		{"another host, no scheme", root, `<img src="//example.org` + a + `">`, nil},
		{"another port", root, `<img src="https://m.example.com:8443` + a + `">`, nil},
		{"another scheme", root, `<img src="http://m.example.com` + a + `">`, nil},
		{"beside the sub-path", sub, `<img src="https://m.example.com` + a + `">`, nil},
		{"not media", root, `<img src="/api/users/self">`, nil},
		{"out of media", root, `<img src="/api/media/../users/self">`, nil},
		{"out of media, escaped", root, `<img src="/api/media/%2e%2e/users/self"><img src="/api/media/..%2fusers/self">`, nil},
		{"out of media, backslashes", root, `<img src="/api/media/..\users\self">`, nil},
		{"a user name", root, `<img src="https://u:p@m.example.com` + a + `">`, nil},
		{"data", root, `<img src="data:image/png;base64,AAAA">`, nil},
		{"no src", root, `<img data-src="` + a + `"> <image src="` + a + `">`, nil},
		{"none", root, "Just words.", nil},
		{"not set up", Client{}, `<img src="` + a + `">`, nil},
	} {
		if got := c.cl.StepPictures(Step{Text: c.text}); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestBodyWithoutPictures(t *testing.T) {
	for _, c := range []struct {
		s    Step
		want string
	}{
		{Step{Text: "![IMG_1.jpg](/api/media/a.jpg)\n\nStir."}, "Stir."},
		{Step{Text: `Stir.<img src="/api/media/a.jpg"/>`}, "Stir."},
		{Step{Text: "![a pan](https://example.org/a.jpg) Stir."}, "a pan Stir."},
		{Step{Text: "![IMG_1.jpg](/api/media/a.jpg)"}, ""},
	} {
		if got := c.s.Body(); got != c.want {
			t.Errorf("Body of %q = %q, want %q", c.s.Text, got, c.want)
		}
	}
}
