package tui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/aliefe04/colophon/internal/config"
	"github.com/aliefe04/colophon/internal/reader"
)

func knownPhoto(t *testing.T) reader.EmbeddedImage {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 255})
	img.SetNRGBA(0, 1, color.NRGBA{B: 255, A: 255})
	img.SetNRGBA(1, 1, color.NRGBA{R: 255, G: 255, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return reader.EmbeddedImage{LineOffset: 1, Alt: "Color photo", Data: b.Bytes(), Width: 2, Height: 2, Pointer: "#epubcfi(/6/2!/4/4)"}
}

func photoReader(t *testing.T) readerModel {
	photo := knownPhoto(t)
	return newReaderModel(&reader.BookContent{Chapters: []reader.Chapter{{Lines: []string{"BEFORE_PHOTO", "AFTER_PHOTO"}, Images: []reader.EmbeddedImage{photo}}}}, "photos", "Photos", nil, 40, 14)
}

func twoPhotoReader(t *testing.T) readerModel {
	first := knownPhoto(t)
	second := knownPhoto(t)
	second.Alt = "Second photo"
	second.Pointer = "#epubcfi(/6/4!/4/4)"
	return newReaderModel(&reader.BookContent{Chapters: []reader.Chapter{
		{Lines: []string{"Chapter one.", "AFTER_ONE"}, Images: []reader.EmbeddedImage{first}},
		{Lines: []string{"Chapter two.", "AFTER_TWO"}, Images: []reader.EmbeddedImage{second}},
	}}, "two-photos", "Two Photos", nil, 40, 14)
}

func readerApp(m readerModel) *App {
	return &App{screen: screenReader, reader: m, width: m.width, height: m.height, prefs: m.prefs}
}

func TestAppViewPopulatesReaderImagesInsideBody(t *testing.T) {
	m := photoReader(t)
	app := readerApp(m)
	view := app.View()
	if len(view.Images) != 1 {
		t.Fatalf("reader view has %d images, want 1", len(view.Images))
	}
	img := view.Images[0]
	if img.Image == nil || img.Key == "" {
		t.Fatal("reader image has no picture or key")
	}
	if !strings.Contains(img.Key, "photos") {
		t.Fatalf("image key %q does not carry the book hash", img.Key)
	}
	if img.X < 0 || img.Y < 0 || img.Width <= 0 || img.Height <= 0 {
		t.Fatalf("image box = %d,%d %dx%d", img.X, img.Y, img.Width, img.Height)
	}
	if img.Fit != tea.FitContain {
		t.Fatalf("image fit = %v, want FitContain", img.Fit)
	}
	if img.Clip == nil {
		t.Fatal("inline image has no clip")
	}
	body := m.bodyViewport()
	if body.Empty() {
		t.Fatal("test terminal has no reader body")
	}
	if img.Clip.Min.X < body.Min.X || img.Clip.Min.Y < body.Min.Y || img.Clip.Max.X > body.Max.X || img.Clip.Max.Y > body.Max.Y {
		t.Fatalf("image clip %v leaves the reader body %v", *img.Clip, body)
	}
}

func TestImageSupportMessageUpdatesAppAndReader(t *testing.T) {
	isolateHome(t)
	app := &App{screen: screenReader, prefs: config.DefaultPreferences(), width: 40, height: 14}
	m := photoReader(t)
	app.reader = m
	before := m.viewImages()
	if len(before) != 1 {
		t.Fatalf("initial images = %d, want 1", len(before))
	}
	next, _ := app.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 20, CellHeight: 20})
	app = next.(*App)
	if app.protocol != tea.ImageProtocolKitty || app.cellW != 20 || app.cellH != 20 {
		t.Fatalf("app image support = %v %dx%d", app.protocol, app.cellW, app.cellH)
	}
	r := app.reader.(readerModel)
	if r.protocol != tea.ImageProtocolKitty || r.cellW != 20 || r.cellH != 20 {
		t.Fatalf("reader image support = %v %dx%d", r.protocol, r.cellW, r.cellH)
	}
	after := app.View().Images
	if len(after) != 1 || after[0].Height == before[0].Height {
		t.Fatalf("cell size change did not recompute photo rows: before height %d, after %+v", before[0].Height, after)
	}
	next, _ = app.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolHalfBlocks})
	app = next.(*App)
	if app.cellW != 10 || app.cellH != 20 {
		t.Fatalf("zero cell size did not default to 10x20: %dx%d", app.cellW, app.cellH)
	}
	newReader := photoReader(t)
	app.showReader(newReader)
	got := app.reader.(readerModel)
	if got.protocol != tea.ImageProtocolHalfBlocks || got.cellW != 10 || got.cellH != 20 {
		t.Fatalf("new reader image support = %v %dx%d", got.protocol, got.cellW, got.cellH)
	}
}

func TestReaderImagesFollowScrollAndLeaveViewport(t *testing.T) {
	m := photoReader(t)
	app := readerApp(m)
	first := app.View().Images
	if len(first) != 1 {
		t.Fatalf("initial images = %d, want 1", len(first))
	}
	y := first[0].Y
	m.scrollDown(1)
	app.reader = m
	shifted := app.View().Images
	if len(shifted) != 1 || shifted[0].Y != y-1 {
		t.Fatalf("scrolling did not move the image row: before Y=%d, after %+v", y, shifted)
	}
	m.scrollDown(60)
	app.reader = m
	if got := app.View().Images; len(got) != 0 {
		t.Fatalf("scrolled-out photo still has %d images", len(got))
	}
}

func TestHiddenAndCaptionsModesChangeVisibleImages(t *testing.T) {
	m := photoReader(t)
	if got := m.viewImages(); len(got) != 1 {
		t.Fatalf("color mode images = %d, want 1", len(got))
	}
	assertNotContains(t, m.render(), "▀")
	p := config.DefaultPreferences()
	p.ImageMode = "captions"
	m.applyPreferences(p)
	if got := m.viewImages(); len(got) != 0 {
		t.Fatalf("captions mode images = %d, want 0", len(got))
	}
	assertContains(t, m.render(), "Color photo")
	assertNotContains(t, m.render(), "▀")
	p.ImageMode = "hidden"
	m.applyPreferences(p)
	if got := m.viewImages(); len(got) != 0 {
		t.Fatalf("hidden mode images = %d, want 0", len(got))
	}
	assertNotContains(t, m.render(), "Color photo")
	assertContains(t, m.render(), "BEFORE_PHOTO")
	assertContains(t, m.render(), "AFTER_PHOTO")
}

func TestGrayscaleModeChangesSuppliedImageToGray(t *testing.T) {
	m := photoReader(t)
	colorImages := m.viewImages()
	if len(colorImages) != 1 {
		t.Fatalf("color mode images = %d, want 1", len(colorImages))
	}
	colored := colorImages[0].Image
	bounds := colored.Bounds()
	foundColor := false
	for y := range bounds.Dy() {
		for x := range bounds.Dx() {
			c := color.NRGBAModel.Convert(colored.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
			if c.R != c.G || c.G != c.B {
				foundColor = true
			}
		}
	}
	if !foundColor {
		t.Fatal("color mode image has no colored pixel")
	}
	p := config.DefaultPreferences()
	p.ImageMode = "grayscale"
	m.applyPreferences(p)
	grayImages := m.viewImages()
	if len(grayImages) != 1 {
		t.Fatalf("grayscale mode images = %d, want 1", len(grayImages))
	}
	if grayImages[0].Key == colorImages[0].Key {
		t.Fatal("grayscale mode kept the color image key")
	}
	gray := grayImages[0].Image
	gb := gray.Bounds()
	if gb.Dx() != bounds.Dx() || gb.Dy() != bounds.Dy() {
		t.Fatalf("grayscale image size = %dx%d, want %dx%d", gb.Dx(), gb.Dy(), bounds.Dx(), bounds.Dy())
	}
	for y := range gb.Dy() {
		for x := range gb.Dx() {
			c := color.NRGBAModel.Convert(gray.At(gb.Min.X+x, gb.Min.Y+y)).(color.NRGBA)
			if c.R != c.G || c.G != c.B {
				t.Fatalf("grayscale left a colored pixel: %+v", c)
			}
		}
	}
}

func TestGrayscaleImagePreservesAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 30, B: 80, A: 128})
	src.SetNRGBA(1, 0, color.NRGBA{A: 0})
	got := grayscaleImage(src)
	first := color.NRGBAModel.Convert(got.At(0, 0)).(color.NRGBA)
	last := color.NRGBAModel.Convert(got.At(1, 0)).(color.NRGBA)
	if first.A != 128 || first.R != first.G || first.G != first.B || last.A != 0 {
		t.Fatalf("grayscale pixels = %+v %+v", first, last)
	}
}

func TestImageHeightCapsInlinePhotoRows(t *testing.T) {
	m := photoReader(t)
	p := config.DefaultPreferences()
	p.ImageHeight = 6
	m.applyPreferences(p)
	images := m.viewImages()
	if len(images) != 1 {
		t.Fatalf("images = %d, want 1", len(images))
	}
	if images[0].Height != 6 {
		t.Fatalf("capped image height = %d, want 6", images[0].Height)
	}
	if images[0].Width <= 0 || images[0].Width > m.contentWidth() {
		t.Fatalf("capped image width = %d, want 1..%d", images[0].Width, m.contentWidth())
	}
}

func TestImageViewerShowsZoomedPannedAndSwitchableImage(t *testing.T) {
	isolateHome(t)
	m := twoPhotoReader(t)
	m.openImage()
	if !m.showImage {
		t.Fatal("photo viewer did not open")
	}
	app := readerApp(m)
	images := app.View().Images
	if len(images) != 1 || images[0].Image == nil {
		t.Fatalf("viewer images = %d, want 1 picture", len(images))
	}
	clip := m.viewerViewport()
	if images[0].Clip == nil || *images[0].Clip != clip {
		t.Fatalf("viewer image clip = %v, want %v", images[0].Clip, clip)
	}
	if clip.Min.Y < 1 || clip.Max.Y > m.height {
		t.Fatalf("viewer viewport %v leaves the viewer frame", clip)
	}
	initialW, initialH := images[0].Width, images[0].Height
	next, _ := app.Update(runeKey("+"))
	app = next.(*App)
	zoomed := app.View().Images
	if len(zoomed) != 1 || zoomed[0].Width <= initialW || zoomed[0].Height <= initialH {
		t.Fatalf("zoom did not enlarge the viewer box: was %dx%d, got %+v", initialW, initialH, zoomed)
	}
	next, _ = app.Update(runeKey("+"))
	app = next.(*App)
	beforePan := app.View().Images[0]
	next, _ = app.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	app = next.(*App)
	afterRight := app.View().Images[0]
	if afterRight.X != beforePan.X-2 {
		t.Fatalf("right pan moved X from %d to %d, want -2 cells", beforePan.X, afterRight.X)
	}
	if afterRight.Clip == nil || *afterRight.Clip != clip {
		t.Fatalf("panned image clip = %v, want %v", afterRight.Clip, clip)
	}
	next, _ = app.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	app = next.(*App)
	afterDown := app.View().Images[0]
	if afterDown.Y != afterRight.Y-1 {
		t.Fatalf("down pan moved Y from %d to %d, want -1 cell", afterRight.Y, afterDown.Y)
	}
	keyBefore := afterDown.Key
	next, _ = app.Update(runeKey("n"))
	app = next.(*App)
	switched := app.View().Images
	if len(switched) != 1 || switched[0].Key == keyBefore {
		t.Fatalf("n did not switch the viewer image: key stayed %q", keyBefore)
	}
	if app.reader.(readerModel).imageSelection != 1 {
		t.Fatalf("image selection = %d after n, want 1", app.reader.(readerModel).imageSelection)
	}
	next, _ = app.Update(runeKey("p"))
	app = next.(*App)
	back := app.View().Images
	if len(back) != 1 || back[0].Key != keyBefore {
		t.Fatalf("p did not return to the first image: key %q, want %q", back[0].Key, keyBefore)
	}
	next, _ = app.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	app = next.(*App)
	if app.reader.(readerModel).showImage {
		t.Fatal("esc did not close the image viewer")
	}
	if inline := app.View().Images; len(inline) > 0 {
		body := app.reader.(readerModel).bodyViewport()
		if inline[0].Clip == nil || *inline[0].Clip != body {
			t.Fatalf("inline image after closing viewer has clip %v, want body %v", inline[0].Clip, body)
		}
	}
}

func TestImageViewerFitsSizesAndKeepsReadingPlace(t *testing.T) {
	isolateHome(t)
	m := photoReader(t)
	m.scrollDown(1)
	chapter, line, offset, part := m.chapterIdx, m.lineOffset, m.withinLineOffset, m.withinLinePart
	next, _ := m.Update(runeKey("I"))
	m = next.(readerModel)
	if !m.showImage {
		t.Fatal("photo view did not open")
	}
	for _, size := range [][2]int{{20, 8}, {40, 14}, {80, 24}} {
		next, _ = m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m = next.(readerModel)
		assertFits(t, m.render(), size[0], size[1])
		assertContains(t, m.render(), "esc")
		assertContains(t, m.render(), "zoom")
		assertContains(t, m.render(), "n/p")
	}
	next, _ = m.Update(runeKey("+"))
	m = next.(readerModel)
	if m.imageZoom <= 1 {
		t.Fatal("zoom did not change image scale")
	}
	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	m = next.(readerModel)
	assertFits(t, m.render(), 80, 24)
	next, cmd := m.Update(runeKey("q"))
	m = next.(readerModel)
	if cmd != nil || m.showImage || m.chapterIdx != chapter || m.lineOffset != line || m.withinLineOffset != offset || m.withinLinePart != part {
		t.Fatal("closing photo view saved or moved the reading position")
	}
}

func TestImageFlowKeepsFollowingTextAndTargetLocation(t *testing.T) {
	m := photoReader(t)
	m.locateImage(0, 0)
	target, ok := m.target()
	if !ok || target.pointer != "#epubcfi(/6/2!/4/4)" {
		t.Fatalf("photo target=%+v, exact=%v", target, ok)
	}
	m.goToChapterStart()
	var foundAfter bool
	for range 20 {
		if strings.Contains(m.render(), "AFTER_PHOTO") {
			foundAfter = true
		}
		before := m.rowIndex()
		m.pageDown()
		if before == m.rowIndex() {
			break
		}
	}
	if !foundAfter {
		t.Fatal("image display hid the following text")
	}
}

func TestImageSettingsPreserveAnUnchangedCloudBookmark(t *testing.T) {
	m := photoReader(t)
	m.locateImage(0, 0)
	m.attach(nil, &resumePoint{source: sourceCloud, isImage: true})
	p := config.DefaultPreferences()
	p.ImageMode = "hidden"
	m.applyPreferences(p)
	if !m.unmoved() {
		t.Fatal("hiding an image made an unchanged Cloud bookmark writable")
	}
}

func TestUntitledLeadingPhotosShowAtChapterStart(t *testing.T) {
	photo := knownPhoto(t)
	photo.LineOffset = 0
	content := &reader.BookContent{Chapters: []reader.Chapter{
		{Lines: []string{"AFTER_LEADING_PHOTO"}, Images: []reader.EmbeddedImage{photo}},
		{Lines: []string{"SECOND_CHAPTER"}, Images: []reader.EmbeddedImage{photo}},
	}}
	m := newReaderModel(content, "leading", "Photos", nil, 40, 14)
	expectImage := func(step string) {
		t.Helper()
		if len(m.viewImages()) == 0 {
			t.Fatalf("%s: leading photo is not visible", step)
		}
	}
	expectImage("initial")
	m.nextChapter()
	expectImage("next chapter")
	m.scrollDown(3)
	m.goToChapterStart()
	expectImage("chapter start")
	m.prevChapter()
	expectImage("previous chapter")
}

func TestViewerMouseWheelDoesNotMoveHiddenReadingPosition(t *testing.T) {
	m := photoReader(t)
	p := config.DefaultPreferences()
	p.Mouse = true
	m.applyPreferences(p)
	m.openImage()
	chapter, line, offset, part := m.chapterIdx, m.lineOffset, m.withinLineOffset, m.withinLinePart
	next, _ := m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	m = next.(readerModel)
	if m.chapterIdx != chapter || m.lineOffset != line || m.withinLineOffset != offset || m.withinLinePart != part {
		t.Fatal("viewing a photo with the wheel moved the hidden book position")
	}
}

func TestMatchingLocalAndCloudPhotoBookmarksDoNotAskOnEveryOpen(t *testing.T) {
	isolateHome(t)
	m := photoReader(t)
	msg := OpenBookMsg{Content: m.content, BookHash: "photos", BookTitle: "Photos",
		Position: &reader.Position{ChapterIndex: 0, LineOffset: 1},
		Cloud:    &resumePoint{source: sourceCloud, chapter: 0, lineOffset: 1, isImage: true, imageIndex: 0},
	}
	app := newTestApp(t)
	app.openReader(msg)
	if app.screen != screenReader {
		t.Fatal("matching saved and native image positions caused a recurring resume choice")
	}
	current := app.reader.(readerModel)
	target, ok := current.target()
	if !ok || target.pointer != "#epubcfi(/6/2!/4/4)" {
		t.Fatal("automatic resume did not prefer the exact native image")
	}
}

func TestOpenOriginalUsesPrivateExactPNGAndReportsLaunchFailure(t *testing.T) {
	resetOriginalExports()
	app := &App{}
	t.Cleanup(func() {
		launchViewerHook = nil
		_ = app.Close()
	})
	photo := knownPhoto(t)
	var opened string
	launchViewerHook = func(cmd *exec.Cmd) error { opened = cmd.Args[len(cmd.Args)-1]; return fmt.Errorf("viewer unavailable") }
	if err := openOriginalPhoto(photo); err == nil {
		t.Fatal("OS viewer failure was reported as successful")
	}
	info, err := os.Stat(opened)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("original image was not private")
	}
	data, err := os.ReadFile(opened)
	if err != nil || !bytes.Equal(data, photo.Data) {
		t.Fatal("opening the original changed its pixels")
	}
	if err := app.Close(); err != nil {
		t.Fatalf("close app: %v", err)
	}
	if !originalSessionClosed() {
		t.Fatal("closing the app did not close the photo session")
	}
	if _, err := os.Stat(opened); !os.IsNotExist(err) {
		t.Fatal("owned original-image export was not cleaned")
	}
}

func TestOriginalLaunchResultStaysWithItsReaderAndIsVisible(t *testing.T) {
	isolateHome(t)
	m := photoReader(t)
	m.openImage()
	app := newTestApp(t)
	app.reader = m
	app.screen = screenSettings
	app.settingsOrigin = screenReader
	app.Update(openOriginalResultMsg{session: m.session, err: fmt.Errorf("launcher unavailable")})
	m = app.reader.(readerModel)
	assertContains(t, m.render(), "Cannot open original")
	other := photoReader(t)
	app.reader = other
	app.screen = screenReader
	app.Update(openOriginalResultMsg{session: m.session, err: fmt.Errorf("stale failure")})
	if app.reader.(readerModel).imageNotice != "" {
		t.Fatal("old reader launch error reached another book")
	}
}

func TestOriginalExportsCannotOutliveSessionShutdown(t *testing.T) {
	resetOriginalExports()
	app := &App{}
	file, err := createOriginalExport()
	if err != nil {
		t.Fatal(err)
	}
	name := file.Name()
	t.Cleanup(func() { _ = file.Close(); _ = os.Remove(name) })
	if err := app.Close(); err != nil {
		t.Fatalf("close app: %v", err)
	}
	if !originalSessionClosed() {
		t.Fatal("closing the app did not close the photo session")
	}
	_ = file.Close()
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatal("shutdown left an image export")
	}
	if file, err := createOriginalExport(); err == nil {
		file.Close()
		t.Fatal("closed session created another export")
	}
}
