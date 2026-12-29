package scene_test

import (
	"testing"

	api "github.com/HuskerMinion/techo5/echod/pkg/addonapi"

	"github.com/nachtschatt3n/techo5-mealie/internal/layout"
	"github.com/nachtschatt3n/techo5-mealie/internal/modeltest"
	"github.com/nachtschatt3n/techo5-mealie/internal/scene"
)

// A step's picture that arrives is one patch of its own column, so the words beside it keep their scroll,
// and one that cannot be had gives its room back to the words.
func TestStepPictureArrives(t *testing.T) {
	for name, wh := range layout.Sizes {
		m, _ := newModel(t, wh[0], wh[1])
		m.OpenRecipe("banana-bread", 1)
		modeltest.Answer(m)
		m.Open().Go(1)
		page := func() (b api.Block) { return scene.PageFor(m.Snapshot(""), "en", scene.Next) }
		waiting := page()
		url := m.PicturesWanted()[0]
		m.SetThumb(url, "t_mash")
		if ps, ok := scene.Diff(waiting, page()); !ok || len(ps) != 1 || ps[0].ID != scene.IDPictures {
			t.Errorf("%s: a picture that arrived is %+v, %v", name, ps, ok)
		}
		m.SetThumb(url, "")
		m.NoPicture(url)
		if _, ok := byID(page(), scene.IDPictures); ok {
			t.Errorf("%s: room is kept for a picture that could not be had", name)
		}
	}
}
