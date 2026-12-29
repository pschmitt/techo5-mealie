// Package images fetches a recipe's picture from Mealie and makes it something the daemon takes by
// image.put: decoded (JPEG, PNG or WebP), cut to the box's shape from the middle, made no larger than the
// box, and written as a JPEG of at most 256 KB and 1280 by 800 pixels.
package images

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/jpeg"
	_ "image/png" // Mealie's pictures, and the fake's
	"io"
	"net/http"
	"strings"
	"time"

	api "github.com/HuskerMinion/techo5/echod/pkg/addonapi"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // Mealie serves WebP

	"github.com/nachtschatt3n/techo5-mealie/internal/mealie"
)

// Limits on what is fetched and decoded: a picture's bytes, and its pixels (the native page's 4 MP for
// the original; min-original is about 2 MP). A phone's photo may have more (smallDecoded).
const (
	MaxFetch  = 8 << 20
	MaxPixels = 4_200_000
)

// MaxScratch is the most memory scaling a picture may take besides the pictures (scratch): the add-on has
// 48 MB in all.
const MaxScratch = 12 << 20

// ErrTooBig is a picture with more pixels than MaxPixels.
var ErrTooBig = errors.New("images: the picture has too many pixels")

// Error is a picture that could not be had or used, by the kind of failure only. An error from the
// transport names the address it fetched, and a picture's address is the Mealie server's, which stays
// out of the log, as the Mealie client keeps it out (mealie.FailKind).
type Error struct{ Kind string }

func (e *Error) Error() string { return "images: " + e.Kind }

// Kind is what the log says of err, a picture's failure from Fetch, Prepare or the daemon's image.put:
// never the picture's address.
func Kind(err error) string {
	var e *Error
	var refused *api.Error
	switch {
	case err == nil:
		return ""
	case errors.As(err, &e):
		return e.Kind
	case errors.Is(err, ErrTooBig):
		return "too many pixels"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.As(err, &refused):
		// The daemon's own refusal: it was given a name and the JPEG, never the address.
		return "refused by the device: " + refused.Code
	}
	return "other"
}

var client = &http.Client{
	Timeout: 15 * time.Second,
	// Only the same host: a picture needs no token and none is sent, but a hop elsewhere is not followed.
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 || !strings.EqualFold(req.URL.Host, via[0].URL.Host) {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

// Fetch is the picture at url, read without the token (Mealie's pictures need none). Its errors are an
// *Error, ctx's own error, never one that carries url.
func Fetch(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, &Error{Kind: "not an address"}
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &Error{Kind: mealie.FailKind(err)}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &Error{Kind: fmt.Sprintf("status %d", resp.StatusCode)}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, MaxFetch+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &Error{Kind: mealie.FailKind(err)}
	}
	if len(b) > MaxFetch {
		return nil, &Error{Kind: "more than 8 MB"}
	}
	return b, nil
}

// Prepare makes picture b fit a box w by h: cut from its middle to the box's shape, scaled down to the
// box (never up), within the daemon's 1280 by 800, as a JPEG of at most api.MaxImage bytes. A decoder
// that panics on a broken picture gives an error instead: Prepare runs in a goroutine of its own, where a
// panic would end the add-on.
func Prepare(b []byte, w, h int) (out []byte, err error) { return prepare(b, w, h, true) }

// Whole is Prepare without the cut: all of the picture, in its own shape, within the box.
func Whole(b []byte, w, h int) (out []byte, err error) { return prepare(b, w, h, false) }

func prepare(b []byte, w, h int, cut bool) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			out, err = nil, &Error{Kind: "could not be decoded"}
		}
	}()
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, &Error{Kind: "could not be decoded"}
	}
	// In 64 bits: on the Show's 32-bit ARM, 50000 by 50000 wraps negative in an int.
	pixels := int64(cfg.Width) * int64(cfg.Height)
	if cfg.Width <= 0 || cfg.Height <= 0 || (pixels > MaxPixels && !smallDecoded(b, pixels)) {
		return nil, ErrTooBig
	}
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, &Error{Kind: "could not be decoded"}
	}
	if y, ok := src.(*image.YCbCr); ok && pixels > MaxPixels {
		src = halve(y)
	}
	var crop image.Rectangle
	var tw, th int
	for {
		crop = src.Bounds()
		if cut {
			crop = centerCrop(crop, w, h)
		}
		tw, th = fit(crop.Dx(), crop.Dy(), w, h)
		y, ok := src.(*image.YCbCr)
		if !ok || scratch(tw, crop) <= MaxScratch || crop.Dx() < 2*tw || crop.Dy() < 2*th {
			break
		}
		src = halve(y)
	}
	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	var scaler draw.Scaler = draw.CatmullRom
	if scratch(tw, crop) > MaxScratch {
		scaler = draw.ApproxBiLinear // needs none
	}
	scaler.Scale(dst, dst.Bounds(), src, crop, draw.Src, nil)
	for _, q := range []int{82, 70, 60, 50, 40, 30, 20} {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: q}); err != nil {
			return nil, err
		}
		if buf.Len() <= api.MaxImage {
			out := buf.Bytes()
			if err := api.ImageBytes(out); err != nil {
				return nil, err
			}
			return out, nil
		}
	}
	return nil, &Error{Kind: "does not fit in 256 KB"}
}

// scratch is the bytes draw.CatmullRom needs besides the pictures to scale crop to w pixels wide: four
// float64 for each of those w in every line of crop.
func scratch(w int, crop image.Rectangle) int64 { return int64(w) * int64(crop.Dy()) * 32 }

// smallDecoded is whether JPEG b, of more than MaxPixels, still decodes to no more bytes than a picture of
// MaxPixels may (four a pixel): a phone's photo has its colors at half the size, a byte and a half a
// pixel. Only a baseline one: the decoder keeps all of a progressive one's coefficients besides.
func smallDecoded(b []byte, pixels int64) bool {
	for i := 2; i+4 <= len(b) && b[i] == 0xff; {
		marker, n := b[i+1], int(b[i+2])<<8|int(b[i+3])
		if marker != 0xc0 {
			i += 2 + n
			continue
		}
		// Length (2), precision (1), height (2), width (2), components (1), then three bytes for each: its
		// id, its sampling across and down, its table.
		f := b[i+2:]
		if len(f) < 17 || f[7] != 3 {
			return false
		}
		across, down := int64(f[9]>>4), int64(f[9]&15)
		if across < 1 || down < 1 || f[12] != 0x11 || f[15] != 0x11 {
			return false
		}
		return pixels+2*pixels/(across*down) <= 4*MaxPixels
	}
	return false
}

// halve is p at half its size, each pixel the mean of four: scaled from there, a large photo needs half
// the scaler's memory.
func halve(p *image.YCbCr) *image.YCbCr {
	r := p.Bounds()
	out := image.NewYCbCr(image.Rect(0, 0, r.Dx()/2, r.Dy()/2), p.SubsampleRatio)
	plane := func(dst, src []byte, dstStride, srcStride int) {
		for y := 0; y*dstStride < len(dst); y++ {
			for x := range dstStride {
				x0, y0 := min(2*x, srcStride-1), min(2*y, len(src)/srcStride-1)
				x1, y1 := min(x0+1, srcStride-1), min(y0+1, len(src)/srcStride-1)
				sum := int(src[y0*srcStride+x0]) + int(src[y0*srcStride+x1]) + int(src[y1*srcStride+x0]) + int(src[y1*srcStride+x1])
				dst[y*dstStride+x] = uint8((sum + 2) / 4)
			}
		}
	}
	plane(out.Y, p.Y, out.YStride, p.YStride)
	plane(out.Cb, p.Cb, out.CStride, p.CStride)
	plane(out.Cr, p.Cr, out.CStride, p.CStride)
	return out
}

// centerCrop is the largest rectangle of r's middle with w:h's shape.
func centerCrop(r image.Rectangle, w, h int) image.Rectangle {
	if w <= 0 || h <= 0 {
		return r
	}
	rw, rh := r.Dx(), r.Dy()
	if rw*h > rh*w { // wider than the box: cut the sides
		cw := rh * w / h
		x := r.Min.X + (rw-cw)/2
		return image.Rect(x, r.Min.Y, x+cw, r.Max.Y)
	}
	ch := rw * h / w
	y := r.Min.Y + (rh-ch)/2
	return image.Rect(r.Min.X, y, r.Max.X, y+ch)
}

// fit is a w by h picture made no larger than the box bw by bh, nor than the daemon's 1280 by 800
// either way up, keeping its shape.
func fit(w, h, bw, bh int) (int, int) {
	if bw <= 0 || bh <= 0 {
		bw, bh = w, h
	}
	long, short := api.MaxImageLong, api.MaxImageShort
	if bh > bw {
		long, short = short, long
	}
	bw, bh = min(bw, long), min(bh, short)
	s := min(1, min(float64(bw)/float64(w), float64(bh)/float64(h)))
	return max(1, int(float64(w)*s+0.5)), max(1, int(float64(h)*s+0.5))
}

// ThumbName is the name a thumbnail at url is put under: t_ and a hash of the address, a name the
// daemon takes (lowercase letters, digits and underscores).
func ThumbName(url string) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(url))
	return fmt.Sprintf("t_%012x", h.Sum64()&0xffffffffffff)
}

// ThumbSize is the square a thumbnail is cut to: native's mealsPlanThumb, 72 units. The daemon draws an
// image block at its own pixels at the screen's scale (72 on a Show 5, 96 on a Show 8), so 72 pixels are
// 72 units on every screen.
const ThumbSize = 72
