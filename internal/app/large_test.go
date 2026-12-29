package app

import (
	"net/http"
	"testing"
	"time"

	"github.com/nachtschatt3n/techo5-mealie/internal/images"
	"github.com/nachtschatt3n/techo5-mealie/internal/scene"
)

// largeShown is the name of the picture shown large, "" for none.
func largeShown(r *rig) string {
	p := r.page()
	if b, ok := p.Find(scene.IDLarge); ok {
		return b.Name
	}
	return ""
}

// A tap on a step's picture shows it large, a swipe goes to the step's next one and no further, and Back
// returns to the step, where the next step's picture is put again.
func TestLargeStepPicture(t *testing.T) {
	r := newRig(t, rigOpt{version: "v1.6.65"})
	r.shown(true)
	r.cmd("show", `{"page":"recipe","recipe":"banana-bread"}`)
	r.touch("next")
	r.clk.Add(time.Second)
	r.touch("picture_0")
	if got := largeShown(r); got != scene.LargeName {
		t.Fatalf("large: %q", got)
	}
	held := r.rec.Images()
	if _, ok := held[scene.LargeName]; !ok {
		t.Error("the large picture was not put")
	}
	name := func(file string) string { return images.ThumbName(r.srv.URL + assets + file) }
	if _, ok := held[name("batter.jpg")]; ok {
		t.Error("the next step's picture is held beside a large one")
	}
	r.touch(scene.IDLargeClose)
	if largeShown(r) != "" || r.a.Model().Open().Step() != 1 {
		t.Errorf("Back: large %q on step %d", largeShown(r), r.a.Model().Open().Step())
	}
	held = r.rec.Images()
	if _, ok := held[scene.LargeName]; ok {
		t.Error("the large picture is held after Back")
	}
	if _, ok := held[name("batter.jpg")]; !ok {
		t.Error("the next step's picture was not put again")
	}

	r.touch("next")
	r.clk.Add(time.Second)
	r.touch("picture_0")
	for _, want := range []string{"tin.jpg", "tin.jpg", "batter.jpg", "batter.jpg"} {
		dir := "left"
		if want == "batter.jpg" {
			dir = "right"
		}
		r.clk.Add(time.Second)
		r.a.swipe(dir)
		r.a.settle()
		r.drain()
		if got := r.a.largeURL; got != r.srv.URL+assets+want {
			t.Errorf("after a swipe %s: %s", dir, got)
		}
	}
	r.a.back()
	r.a.settle()
	if largeShown(r) != "" || r.a.Model().Open().Step() != 2 {
		t.Errorf("the back gesture: large %q on step %d", largeShown(r), r.a.Model().Open().Step())
	}
}

// The recipe's photo is shown large from the overview; the page put away, it is not there on the next look.
func TestLargePhoto(t *testing.T) {
	r := newRig(t, rigOpt{version: "v1.6.65"})
	r.shown(true)
	r.cmd("show", `{"page":"recipe","recipe":"lentil-curry"}`)
	r.touch(scene.IDPhoto)
	if got := largeShown(r); got != scene.LargeName {
		t.Fatalf("large: %q", got)
	}
	r.shown(false)
	r.shown(true)
	if largeShown(r) != "" {
		t.Error("the large photo is back after the page was put away")
	}
}

// A large picture that cannot be had is asked for once, and the small one stays in its place.
func TestLargePictureFails(t *testing.T) {
	r := newRig(t, rigOpt{version: "v1.6.65"})
	r.shown(true)
	r.cmd("show", `{"page":"recipe","recipe":"banana-bread"}`)
	r.touch("next")
	r.fake.Status(assets, http.StatusNotFound)
	before := r.fake.Count("GET", assets)
	r.touch("picture_0")
	for range 3 {
		r.clk.Add(time.Second)
		r.a.Tick()
		r.drain()
	}
	if got := largeShown(r); got != images.ThumbName(r.srv.URL+assets+"mash.jpg") {
		t.Errorf("large: %q, want the small picture", got)
	}
	if n := r.fake.Count("GET", assets) - before; n != 1 {
		t.Errorf("%d reads", n)
	}
}
