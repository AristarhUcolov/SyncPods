// Command genicons draws the SyncPods logo and writes every icon the
// project needs: PNG/ICO assets, Android launcher icons and the Windows
// resource objects (.syso) with icon, manifest and version information.
//
//	go run ./tools/genicons -version 1.4.0
//
// It is run from the repository root.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

func main() {
	ver := flag.String("version", "1.4.0", "version written into the Windows resources")
	flag.Parse()

	write("internal/assets/icon.png", pngBytes(render(256)))
	write("internal/assets/tray.png", pngBytes(render(64)))
	write("internal/assets/icon.ico", icoBytes(16, 20, 24, 32, 40, 48, 64, 128, 256))
	write("internal/assets/tray.ico", icoBytes(16, 20, 24, 32, 40, 48, 64))
	write("packaging/linux/syncpods.png", pngBytes(render(256)))

	for dir, size := range map[string]int{"mdpi": 48, "hdpi": 72, "xhdpi": 96, "xxhdpi": 144, "xxxhdpi": 192} {
		b := pngBytes(render(size))
		write(filepath.Join("android/app/src/main/res", "mipmap-"+dir, "ic_launcher.png"), b)
		write(filepath.Join("android/app/src/main/res", "mipmap-"+dir, "ic_launcher_round.png"), pngBytes(renderRound(size)))
	}

	for _, arch := range []struct {
		name string
		arch winres.Arch
	}{{"amd64", winres.ArchAMD64}, {"arm64", winres.ArchARM64}, {"386", winres.ArchI386}} {
		write("cmd/syncpods/rsrc_windows_"+arch.name+".syso", syso(*ver, arch.arch))
	}
}

func write(path string, b []byte) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Println("wrote", path)
}

func pngBytes(img image.Image) []byte {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		log.Fatal(err)
	}
	return buf.Bytes()
}

func icoBytes(sizes ...int) []byte {
	var imgs []image.Image
	for _, s := range sizes {
		imgs = append(imgs, render(s))
	}
	icon, err := winres.NewIconFromImages(imgs)
	if err != nil {
		log.Fatal(err)
	}
	var buf bytes.Buffer
	if err := icon.SaveICO(&buf); err != nil {
		log.Fatal(err)
	}
	return buf.Bytes()
}

func syso(ver string, arch winres.Arch) []byte {
	rs := winres.ResourceSet{}
	var imgs []image.Image
	for _, s := range []int{16, 20, 24, 32, 40, 48, 64, 128, 256} {
		imgs = append(imgs, render(s))
	}
	icon, err := winres.NewIconFromImages(imgs)
	if err != nil {
		log.Fatal(err)
	}
	if err := rs.SetIcon(winres.ID(1), icon); err != nil {
		log.Fatal(err)
	}
	rs.SetManifest(winres.AppManifest{
		Description:         "SyncPods",
		Compatibility:       winres.Win10AndAbove,
		DPIAwareness:        winres.DPIPerMonitorV2,
		UseCommonControlsV6: true,
		LongPathAware:       true,
	})
	vi := version.Info{}
	vi.SetFileVersion(ver)
	vi.SetProductVersion(ver)
	for k, v := range map[string]string{
		version.ProductName:      "SyncPods",
		version.FileDescription:  "SyncPods – AirPods for Windows, Linux and Android",
		version.CompanyName:      "SyncPods contributors",
		version.LegalCopyright:   "GNU GPL v3. AirPods is a trademark of Apple Inc.",
		version.OriginalFilename: "SyncPods.exe",
		version.InternalName:     "SyncPods",
	} {
		if err := vi.Set(0x0409, k, v); err != nil {
			log.Fatal(err)
		}
	}
	rs.SetVersionInfo(vi)
	var buf bytes.Buffer
	if err := rs.WriteObject(&buf, arch); err != nil {
		log.Fatal(err)
	}
	return buf.Bytes()
}

// ---------------------------------------------------------------------------
// Drawing. Shapes are described in a 64×64 space (like assets/img/logo.svg)
// with signed distance functions and rendered with 5×5 supersampling.

type vec struct{ x, y float64 }

func sdCircle(p, c vec, r float64) float64 { return math.Hypot(p.x-c.x, p.y-c.y) - r }

func sdRoundRect(p vec, x0, y0, x1, y1, r float64) float64 {
	cx, cy := (x0+x1)/2, (y0+y1)/2
	hx, hy := (x1-x0)/2-r, (y1-y0)/2-r
	dx, dy := math.Abs(p.x-cx)-hx, math.Abs(p.y-cy)-hy
	out := math.Hypot(math.Max(dx, 0), math.Max(dy, 0))
	return out + math.Min(math.Max(dx, dy), 0) - r
}

// pods is the white AirPods glyph.
func pods(p vec, small bool) float64 {
	headR, stemW := 8.0, 6.0
	if small { // bolder shapes for tray sizes
		headR, stemW = 9.0, 7.0
	}
	l := math.Min(sdCircle(p, vec{21.8, 23}, headR), sdRoundRect(p, 28-stemW, 22, 28, 50, stemW/2))
	r := math.Min(sdCircle(p, vec{42.2, 23}, headR), sdRoundRect(p, 36, 22, 36+stemW, 50, stemW/2))
	return math.Min(l, r)
}

func smile(p vec) float64 {
	if p.y < 49.5 || p.x < 27 || p.x > 37 {
		return 1
	}
	return math.Abs(math.Hypot(p.x-32, p.y-41.2)-11) - 1.2
}

var stops = []struct {
	t       float64
	r, g, b float64
}{{0, 0x6e, 0x8b, 0xff}, {0.5, 0x3b, 0x5b, 0xfd}, {1, 0x7a, 0x3c, 0xf0}}

func gradient(t float64) (float64, float64, float64) {
	t = math.Max(0, math.Min(1, t))
	for i := 1; i < len(stops); i++ {
		if t <= stops[i].t {
			a, b := stops[i-1], stops[i]
			f := (t - a.t) / (b.t - a.t)
			return a.r + (b.r-a.r)*f, a.g + (b.g-a.g)*f, a.b + (b.b-a.b)*f
		}
	}
	s := stops[len(stops)-1]
	return s.r, s.g, s.b
}

func render(size int) *image.NRGBA { return draw(size, false) }

// renderRound is the circular Android launcher variant.
func renderRound(size int) *image.NRGBA { return draw(size, true) }

func draw(size int, round bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	const ss = 5
	small := size <= 32
	scale := 64 / float64(size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var bgA, rr, gg, bb float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					p := vec{(float64(x) + (float64(sx)+0.5)/ss) * scale, (float64(y) + (float64(sy)+0.5)/ss) * scale}
					var bgD float64
					if round {
						bgD = sdCircle(p, vec{32, 32}, 32)
					} else {
						bgD = sdRoundRect(p, 0, 0, 64, 64, 15)
					}
					if bgD > 0 {
						continue
					}
					bgA++
					r, g, b := gradient((p.x + p.y) / 128)
					white := 0.0
					if pods(p, small) <= 0 {
						white = 1
					} else if !small && smile(p) <= 0 {
						white = 0.75
					}
					rr += r*(1-white) + 255*white
					gg += g*(1-white) + 255*white
					bb += b*(1-white) + 255*white
				}
			}
			if bgA == 0 {
				continue
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(rr / bgA)),
				G: uint8(math.Round(gg / bgA)),
				B: uint8(math.Round(bb / bgA)),
				A: uint8(math.Round(bgA / (ss * ss) * 255)),
			})
		}
	}
	return img
}
