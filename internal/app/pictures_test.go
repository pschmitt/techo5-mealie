package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nachtschatt3n/techo5-mealie/internal/images"
	"github.com/nachtschatt3n/techo5-mealie/internal/scene"
)

const assets = "/api/media/recipes/r-banana-bread/assets/"

// A step's pictures: read once a step ahead, without the token, shown with their step, let go 10 s after,
// and never read from another server.
func TestStepPictures(t *testing.T) {
	r := newRig(t, rigOpt{version: "v1.6.65"})
	r.shown(true)
	r.cmd("show", `{"page":"recipe","recipe":"banana-bread"}`)
	name := func(file string) string { return images.ThumbName(r.srv.URL + assets + file) }
	onPage := func(file string) bool {
		p := r.page()
		for _, n := range p.Images() {
			if n == name(file) {
				return true
			}
		}
		return false
	}
	if _, ok := r.rec.Images()[name("mash.jpg")]; !ok || onPage("mash.jpg") {
		t.Errorf("on the overview: the first step's picture put %v, shown %v", ok, onPage("mash.jpg"))
	}
	r.touch("next")
	if !onPage("mash.jpg") {
		t.Error("step 1 does not show its picture")
	}
	r.touch("next")
	if !onPage("batter.jpg") || !onPage("tin.jpg") || onPage("mash.jpg") {
		t.Error("step 2 does not show its two pictures alone")
	}
	r.touch("next")
	if p := r.page(); len(p.Images()) != 1 { // the recipe's photo
		t.Errorf("step 3, whose picture is on another server, shows %v", p.Images())
	}
	for _, q := range r.fake.Log() {
		if strings.HasPrefix(q.Path, "/api/media/") && q.Auth {
			t.Errorf("%s was read with the token", q.Path)
		}
		if strings.Contains(q.Path, "elsewhere") {
			t.Errorf("%s was read", q.Path)
		}
	}
	if n := r.fake.Count("GET", assets); n != 3 {
		t.Errorf("%d reads of 3 pictures", n)
	}
	r.touch("view_plan")
	r.clk.Add(10 * time.Second)
	r.a.Tick()
	r.drain()
	for _, f := range []string{"mash.jpg", "batter.jpg", "tin.jpg"} {
		if _, ok := r.rec.Images()[name(f)]; ok {
			t.Errorf("%s is held 10 s after Cooking", f)
		}
	}
}

// A picture that cannot be had leaves the step's words the page, and is tried again after ThumbRetry.
func TestStepPictureFails(t *testing.T) {
	r := newRig(t, rigOpt{version: "v1.6.65"})
	r.fake.Status(assets, http.StatusNotFound)
	r.shown(true)
	r.cmd("show", `{"page":"recipe","recipe":"banana-bread"}`)
	r.touch("next")
	pictures := func() bool {
		p := r.page()
		return strings.Contains(string(mustJSON(t, p)), `"id":"`+scene.IDPictures+`"`)
	}
	if pictures() {
		t.Error("room is kept for a picture that is not there")
	}
	r.fake.Status(assets, 0)
	r.clk.Add(ThumbRetry)
	r.a.Tick()
	r.drain()
	if !pictures() {
		t.Error("the picture was not tried again")
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
