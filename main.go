package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"fmt"
	"image/color"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/ebitengine/oto/v3"
)

//go:embed assets/pixel.otf
var pixelFontBytes []byte

var pixelFont = fyne.NewStaticResource("pixel.otf", pixelFontBytes)

var noteNames = []string{
	"C", "C♯", "D", "D♯", "E", "F",
	"F♯", "G", "G♯", "A", "A♯", "B",
}

var scaleSteps = map[string][]int{
	"Major":            {0, 2, 4, 5, 7, 9, 11},
	"Natural Minor":    {0, 2, 3, 5, 7, 8, 10},
	"Dorian":           {0, 2, 3, 5, 7, 9, 10},
	"Phrygian":         {0, 1, 3, 5, 7, 8, 10},
	"Lydian":           {0, 2, 4, 6, 7, 9, 11},
	"Mixolydian":       {0, 2, 4, 5, 7, 9, 10},
	"Locrian":          {0, 1, 3, 5, 6, 8, 10},
	"Harmonic Minor":   {0, 2, 3, 5, 7, 8, 11},
	"Melodic Minor":    {0, 2, 3, 5, 7, 9, 11},
	"Whole Tone":       {0, 2, 4, 6, 8, 10, 12},
	"Neapolitan Minor": {0, 1, 3, 5, 7, 8, 11},
}

var moodPatterns = map[string][][]int{
	"Hopeful": {
		{1, 5, 6, 4}, {1, 4, 5, 1}, {6, 4, 1, 5},
	},
	"Bittersweet": {
		{6, 4, 1, 5}, {1, 5, 6, 3}, {4, 5, 3, 6},
	},
	"Tender": {
		{1, 3, 6, 4}, {1, 6, 4, 5}, {4, 1, 5, 6},
	},
	"Dramatic": {
		{6, 4, 5, 1}, {1, 5, 2, 6}, {4, 5, 6, 3},
	},
	"Reflective": {
		{1, 6, 2, 5}, {6, 2, 5, 1}, {1, 4, 1, 5},
	},
	"Mysterious": {
		{1, 2, 6, 5}, {1, 6, 2, 3}, {1, 4, 2, 1},
	},
	"Dreamy": {
		{1, 4, 6, 3}, {1, 6, 4, 2}, {6, 3, 1, 5},
	},
	"Restless": {
		{1, 2, 5, 6}, {1, 3, 4, 2}, {6, 2, 4, 5},
	},
}

var romanNames = []string{"I", "II", "III", "IV", "V", "VI", "VII"}

type chord struct {
	name  string
	roman string
	notes []int
}

func pitchClassForKey(key string) int {
	for i, name := range noteNames {
		if name == key {
			return i
		}
	}
	return 0
}

func scaleTone(steps []int, degree int) int {
	octave := degree / len(steps)
	index := degree % len(steps)
	return steps[index] + octave*12
}

func chordQuality(notes []int) string {
	if len(notes) < 3 {
		return ""
	}

	third := notes[1] - notes[0]
	fifth := notes[2] - notes[0]

	switch {
	case third == 3 && fifth == 6:
		return "dim"
	case third == 4 && fifth == 8:
		return "aug"
	case third == 3:
		return "m"
	default:
		return ""
	}
}

func makeChord(key, scaleName string, degree int, extension, voicing, inversion string) chord {
	steps := scaleSteps[scaleName]
	rootPC := pitchClassForKey(key)
	root := 48 + rootPC + scaleTone(steps, degree-1)

	notes := []int{
		root,
		root + scaleTone(steps, degree-1+2) - scaleTone(steps, degree-1),
		root + scaleTone(steps, degree-1+4) - scaleTone(steps, degree-1),
	}

	if extension == "7ths" || extension == "9ths" {
		notes = append(notes,
			root+scaleTone(steps, degree-1+6)-scaleTone(steps, degree-1))
	}
	if extension == "9ths" {
		notes = append(notes,
			root+scaleTone(steps, degree-1+8)-scaleTone(steps, degree-1))
	}

	quality := chordQuality(notes)
	name := noteNames[(rootPC+scaleTone(steps, degree-1))%12] + quality

	if extension == "7ths" || extension == "9ths" {
		name += "7"
	}
	if extension == "9ths" {
		name += "9"
	}

	switch voicing {
	case "Open":
		if len(notes) >= 3 {
			notes[1] += 12
		}
	case "Wide":
		if len(notes) >= 3 {
			notes[1] += 12
			notes[2] += 12
		}
	}

	invertBy := 0
	switch inversion {
	case "1st inversion":
		invertBy = 1
	case "2nd inversion":
		invertBy = 2
	case "3rd inversion":
		invertBy = 3
	case "Random inversion":
		invertBy = rand.Intn(len(notes))
	}

	if len(notes) > 0 {
		invertBy %= len(notes)
	}
	for i := 0; i < invertBy; i++ {
		notes[0] += 12
		notes = append(notes[1:], notes[0])
	}

	roman := romanNames[(degree-1)%len(romanNames)]
	switch quality {
	case "m":
		roman = strings.ToLower(roman)
	case "dim":
		roman += "°"
	case "aug":
		roman += "+"
	}

	return chord{name: name, roman: roman, notes: notes}
}

func buildProgression(
	key, scaleName, mood, style string,
	length int,
	surprise float64,
	extension, voicing, inversion string,
) []chord {
	patterns := moodPatterns[mood]
	if len(patterns) == 0 {
		patterns = moodPatterns["Hopeful"]
	}
	pattern := patterns[rand.Intn(len(patterns))]
	degrees := make([]int, length)

	for i := range degrees {
		degrees[i] = pattern[i%len(pattern)]
	}

	switch style {
	case "Cinematic":
		if length > 2 {
			degrees[length-1] = 1
		}
	case "Wandering":
		for i := 1; i < length; i++ {
			if rand.Float64() < 0.35 {
				degrees[i] = rand.Intn(7) + 1
			}
		}
	case "Minimal":
		for i := 1; i < length; i++ {
			if rand.Float64() < 0.45 {
				degrees[i] = degrees[i-1]
			}
		}
	case "Arcade":
		for i := 1; i < length; i++ {
			if rand.Float64() < 0.45 {
				degrees[i] = ((degrees[i-1]+rand.Intn(3)+6)%7)+1
			}
		}
	}

	for i := 1; i < length; i++ {
		if rand.Float64() < surprise {
			degrees[i] = rand.Intn(7) + 1
		}
	}

	result := make([]chord, 0, length)
	for _, degree := range degrees {
		result = append(result, makeChord(
			key, scaleName, degree, extension, voicing, inversion,
		))
	}
	return result
}

func renderChordPCM(midiNotes []int, referenceHz, cents float64, duration time.Duration) []byte {
	const sampleRate = 44100
	samples := int(float64(sampleRate) * duration.Seconds())
	var pcm bytes.Buffer

	for i := 0; i < samples; i++ {
		t := float64(i) / sampleRate
		envelope := math.Min(1, t*14) * math.Exp(-2.4*t)
		sample := 0.0

		for _, midi := range midiNotes {
			frequency := referenceHz *
				math.Pow(2, float64(midi-69)/12) *
				math.Pow(2, cents/1200)
			sample += math.Sin(2*math.Pi*frequency*t) +
				0.18*math.Sin(4*math.Pi*frequency*t)
		}

		if len(midiNotes) > 0 {
			sample /= float64(len(midiNotes))
		}
		sample *= envelope * 0.62
		sample = math.Max(-1, math.Min(1, sample))
		_ = binary.Write(&pcm, binary.LittleEndian, int16(sample*32767))
	}

	return pcm.Bytes()
}

func midiVLQ(value uint32) []byte {
	buffer := [4]byte{}
	i := len(buffer) - 1
	buffer[i] = byte(value & 0x7F)

	for value >>= 7; value > 0; value >>= 7 {
		i--
		buffer[i] = byte(value&0x7F) | 0x80
	}
	return buffer[i:]
}

func makeMIDI(chords []chord, bpm int) []byte {
	var track bytes.Buffer
	microsPerBeat := uint32(60_000_000 / bpm)

	track.Write([]byte{
		0x00, 0xFF, 0x51, 0x03,
		byte(microsPerBeat >> 16),
		byte(microsPerBeat >> 8),
		byte(microsPerBeat),
	})

	const ticksPerBeat = 480
	const ticksPerChord = 960

	for _, c := range chords {
		for _, note := range c.notes {
			n := note
			if n < 0 {
				n = 0
			}
			if n > 127 {
				n = 127
			}
			track.Write([]byte{0x00, 0x90, byte(n), 90})
		}

		for i, note := range c.notes {
			delta := uint32(0)
			if i == 0 {
				delta = ticksPerChord
			}
			n := note
			if n < 0 {
				n = 0
			}
			if n > 127 {
				n = 127
			}
			track.Write(midiVLQ(delta))
			track.Write([]byte{0x80, byte(n), 0})
		}
	}

	track.Write([]byte{0x00, 0xFF, 0x2F, 0x00})

	var file bytes.Buffer
	file.WriteString("MThd")
	_ = binary.Write(&file, binary.BigEndian, uint32(6))
	_ = binary.Write(&file, binary.BigEndian, uint16(0))
	_ = binary.Write(&file, binary.BigEndian, uint16(1))
	_ = binary.Write(&file, binary.BigEndian, uint16(ticksPerBeat))
	file.WriteString("MTrk")
	_ = binary.Write(&file, binary.BigEndian, uint32(track.Len()))
	file.Write(track.Bytes())

	return file.Bytes()
}

func exportDirConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "chordprog-dir.txt"), nil
}

func loadExportDir(fallback string) string {
	path, err := exportDirConfigPath()
	if err != nil {
		return fallback
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fallback
	}
	dir := strings.TrimSpace(string(data))
	if dir == "" {
		return fallback
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return fallback
	}
	return dir
}

func saveExportDir(dir string) error {
	path, err := exportDirConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(dir+"\n"), 0600)
}

func makeExportFilename(dir, key, scale, mood, style string) string {
	moodTags := map[string]string{
		"Hopeful": "bright", "Bittersweet": "velvet", "Tender": "soft",
		"Dramatic": "epic", "Reflective": "echo", "Mysterious": "lunar",
		"Dreamy": "dreamy", "Restless": "neon",
	}
	styleTags := map[string]string{
		"Cinematic": "cine", "Wandering": "roam",
		"Minimal": "minimal", "Arcade": "arcade",
	}
	titles := []string{
		"comet", "glow", "muse", "bloom", "orbit",
		"drift", "spark", "echo", "ripple", "nova",
	}

	slug := func(value string) string {
		value = strings.ToLower(value)
		return strings.NewReplacer("♯", "sharp", " ", "-").Replace(value)
	}

	moodTag := moodTags[mood]
	if moodTag == "" {
		moodTag = slug(mood)
	}

	styleTag := styleTags[style]
	if styleTag == "" {
		styleTag = slug(style)
	}

	for {
		title := titles[rand.Intn(len(titles))]
		suffix := fmt.Sprintf("%03x", rand.Intn(1<<12))
		filename := fmt.Sprintf(
			"%s-%s-%s-%s-%s-%s.mid",
			moodTag, slug(key), slug(scale), styleTag, title, suffix,
		)
		if _, err := os.Stat(filepath.Join(dir, filename)); os.IsNotExist(err) {
			return filename
		}
	}
}

type chordProgTheme struct{}

func (chordProgTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameBackground:
		return color.NRGBA{R: 0, G: 0, B: 0, A: 255}
	case theme.ColorNameButton:
		return color.NRGBA{R: 24, G: 0, B: 5, A: 255}
	case theme.ColorNamePrimary, theme.ColorNameFocus:
		return color.NRGBA{R: 255, G: 0, B: 48, A: 255}
	case theme.ColorNameHover:
		return color.NRGBA{R: 90, G: 0, B: 18, A: 255}
	case theme.ColorNameForeground:
		return color.NRGBA{R: 255, G: 240, B: 243, A: 255}
	case theme.ColorNameDisabled:
		return color.NRGBA{R: 105, G: 75, B: 80, A: 255}
	default:
		return theme.DefaultTheme().Color(name, theme.VariantDark)
	}
}

func (chordProgTheme) Font(style fyne.TextStyle) fyne.Resource {
	return pixelFont
}

func (chordProgTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return theme.DefaultTheme().Icon(name)
}

func (chordProgTheme) Size(name fyne.ThemeSizeName) float32 {
	return theme.DefaultTheme().Size(name)
}

type pianoKey struct {
	rect *canvas.Rectangle
	pc   int
	tap  *keyTapArea
}

// keyTapArea is an invisible widget placed over a piano key.
type keyTapArea struct {
	widget.BaseWidget
	onTap func()
}

func newKeyTapArea(onTap func()) *keyTapArea {
	t := &keyTapArea{onTap: onTap}
	t.ExtendBaseWidget(t)
	return t
}

func (t *keyTapArea) Tapped(*fyne.PointEvent) {
	if t.onTap != nil {
		t.onTap()
	}
}

func (t *keyTapArea) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.NRGBA{A: 0}))
}

func isBlackKey(pc int) bool {
	return pc == 1 || pc == 3 || pc == 6 || pc == 8 || pc == 10
}

func newPiano() (*fyne.Container, []*pianoKey) {
	const whiteWidth, whiteHeight = 48, 112

	board := container.NewWithoutLayout()
	keys := make([]*pianoKey, 0, 12)
	whiteColor := color.NRGBA{R: 244, G: 241, B: 235, A: 255}
	borderColor := color.NRGBA{R: 36, G: 28, B: 35, A: 255}
	whitePCs := []int{0, 2, 4, 5, 7, 9, 11}

	for i, pc := range whitePCs {
		x := float32(i * whiteWidth)
		rect := canvas.NewRectangle(whiteColor)
		rect.StrokeColor = borderColor
		rect.StrokeWidth = 1
		rect.Move(fyne.NewPos(x, 0))
		rect.Resize(fyne.NewSize(whiteWidth, whiteHeight))

		label := canvas.NewText(noteNames[pc], color.Black)
		label.TextSize = 11
		label.Move(fyne.NewPos(x+14, whiteHeight-22))

		board.Add(rect)
		board.Add(label)
		keys = append(keys, &pianoKey{rect: rect, pc: pc})
	}

	blackPositions := map[int]int{1: 1, 3: 2, 6: 4, 8: 5, 10: 6}
	for pc, whiteIndex := range blackPositions {
		x := float32(whiteIndex*whiteWidth - 14)
		rect := canvas.NewRectangle(color.NRGBA{R: 32, G: 26, B: 34, A: 255})
		rect.StrokeColor = borderColor
		rect.StrokeWidth = 1
		rect.Move(fyne.NewPos(x, 0))
		rect.Resize(fyne.NewSize(28, 70))

		label := canvas.NewText(noteNames[pc], color.White)
		label.TextSize = 9
		label.Move(fyne.NewPos(x+3, 47))

		board.Add(rect)
		board.Add(label)
		keys = append(keys, &pianoKey{rect: rect, pc: pc})
	}

	// Add transparent hit areas above the key artwork.
	for _, key := range keys {
		x := float32(0)
		width := float32(whiteWidth)
		height := float32(whiteHeight)

		if isBlackKey(key.pc) {
			whiteIndex := blackPositions[key.pc]
			x = float32(whiteIndex*whiteWidth - 14)
			width = 28
			height = 70
		} else {
			for i, pc := range whitePCs {
				if pc == key.pc {
					x = float32(i * whiteWidth)
					break
				}
			}
		}

		key.tap = newKeyTapArea(nil)
		key.tap.Move(fyne.NewPos(x, 0))
		key.tap.Resize(fyne.NewSize(width, height))
		board.Add(key.tap)
	}

	board.Resize(fyne.NewSize(7*whiteWidth, whiteHeight))
	return board, keys
}

func resetKeyboard(keys []*pianoKey) {
	for _, key := range keys {
		if isBlackKey(key.pc) {
			key.rect.FillColor = color.NRGBA{R: 32, G: 26, B: 34, A: 255}
		} else {
			key.rect.FillColor = color.NRGBA{R: 244, G: 241, B: 235, A: 255}
		}
		key.rect.Refresh()
	}
}

// knob is a draggable circular control.
type knob struct {
	widget.BaseWidget

	label    string
	min      float64
	max      float64
	step     float64
	value    float64
	onChange func(float64)
}

func newKnob(label string, min, max, step, value float64, onChange func(float64)) *knob {
	k := &knob{
		label: label, min: min, max: max, step: step,
		value: value, onChange: onChange,
	}
	k.ExtendBaseWidget(k)
	return k
}

func (k *knob) Value() float64 {
	return k.value
}

func (k *knob) setValue(value float64) {
	value = math.Max(k.min, math.Min(k.max, value))
	if k.step > 0 {
		value = k.min + math.Round((value-k.min)/k.step)*k.step
	}
	value = math.Max(k.min, math.Min(k.max, value))

	if value == k.value {
		return
	}

	k.value = value
	if k.onChange != nil {
		k.onChange(value)
	}
	k.Refresh()
}

func (k *knob) Tapped(*fyne.PointEvent) {
	k.setValue(k.value + k.step)
}

func (k *knob) Dragged(event *fyne.DragEvent) {
	rangeSize := k.max - k.min
	if rangeSize > 0 {
		k.setValue(k.value - float64(event.Dragged.DY)*rangeSize/140)
	}
}

func (k *knob) DragEnd() {}

func (k *knob) CreateRenderer() fyne.WidgetRenderer {
	dial := canvas.NewCircle(color.NRGBA{R: 35, G: 28, B: 36, A: 255})
	dial.StrokeColor = color.NRGBA{R: 90, G: 0, B: 18, A: 255}
	dial.StrokeWidth = 3

	progress := make([]*canvas.Line, 60)
	for i := range progress {
		progress[i] = canvas.NewLine(color.NRGBA{R: 255, G: 0, B: 48, A: 0})
		progress[i].StrokeWidth = 3
	}

	pointer := canvas.NewLine(color.NRGBA{R: 255, G: 240, B: 243, A: 255})
	pointer.StrokeWidth = 3

	label := canvas.NewText(k.label, color.NRGBA{R: 255, G: 240, B: 243, A: 255})
	label.Alignment = fyne.TextAlignCenter

	value := canvas.NewText("", color.NRGBA{R: 255, G: 240, B: 243, A: 255})
	value.Alignment = fyne.TextAlignCenter

	return &knobRenderer{
		k: k, dial: dial, progress: progress,
		pointer: pointer, label: label, value: value,
	}
}

type knobRenderer struct {
	k       *knob
	dial    *canvas.Circle
	progress []*canvas.Line
	pointer *canvas.Line
	label   *canvas.Text
	value   *canvas.Text
}
func (r *knobRenderer) Layout(size fyne.Size) {
	centerX, centerY := size.Width/2, float32(32)
	radius := float32(25)

	r.dial.Resize(fyne.NewSize(radius*2, radius*2))
	r.dial.Move(fyne.NewPos(centerX-radius, centerY-radius))

	fraction := 0.0
	if r.k.max > r.k.min {
		fraction = (r.k.value - r.k.min) / (r.k.max - r.k.min)
	}
	fraction = math.Max(0, math.Min(1, fraction))

	const startAngle = -135.0
	const sweepAngle = 270.0
	ringRadius := radius + 4

	filled := int(math.Round(fraction * float64(len(r.progress))))
	for i, segment := range r.progress {
		if i >= filled {
			segment.StrokeColor = color.NRGBA{R: 255, G: 0, B: 48, A: 0}
			continue
		}

		a1 := (startAngle + sweepAngle*float64(i)/float64(len(r.progress))) * math.Pi / 180
		a2 := (startAngle + sweepAngle*float64(i+1)/float64(len(r.progress))) * math.Pi / 180

		segment.Position1 = fyne.NewPos(
			centerX+float32(math.Cos(a1))*ringRadius,
			centerY+float32(math.Sin(a1))*ringRadius,
		)
		segment.Position2 = fyne.NewPos(
			centerX+float32(math.Cos(a2))*ringRadius,
			centerY+float32(math.Sin(a2))*ringRadius,
		)
		segment.StrokeColor = color.NRGBA{R: 255, G: 0, B: 48, A: 255}
	}

	angle := (startAngle + sweepAngle*fraction) * math.Pi / 180
	r.pointer.Position1 = fyne.NewPos(centerX, centerY)
	r.pointer.Position2 = fyne.NewPos(
		centerX+float32(math.Cos(angle))*radius*0.72,
		centerY+float32(math.Sin(angle))*radius*0.72,
	)

	r.label.Text = r.k.label
	r.label.TextSize = 12
	r.label.Resize(fyne.NewSize(size.Width, 18))
	r.label.Move(fyne.NewPos(0, 60))

	r.value.Text = r.k.displayValue()
	r.value.TextSize = 11
	r.value.Resize(fyne.NewSize(size.Width, 18))
	r.value.Move(fyne.NewPos(0, 77))
}

func (r *knobRenderer) Refresh() {
	r.Layout(r.k.Size())
	for _, object := range r.Objects() {
		canvas.Refresh(object)
	}
}

func (k *knob) displayValue() string {
	switch k.label {
	case "Length":
		return fmt.Sprintf("%.0f chords", k.value)
	case "Surprise":
		return fmt.Sprintf("%.0f%%", k.value)
	case "Tempo":
		return fmt.Sprintf("%.0f BPM", k.value)
	case "Reference":
		return fmt.Sprintf("%.0f Hz", k.value)
	case "Microtuning":
		return fmt.Sprintf("%+.0f cents", k.value)
	default:
		return fmt.Sprintf("%.0f", k.value)
	}
}

func (r *knobRenderer) MinSize() fyne.Size {
	return fyne.NewSize(88, 98)
}

func (r *knobRenderer) Objects() []fyne.CanvasObject {
	objects := []fyne.CanvasObject{r.dial}
	for _, segment := range r.progress {
		objects = append(objects, segment)
	}
	return append(objects, r.pointer, r.label, r.value)
}


func (r *knobRenderer) Destroy() {}

func main() {
	audioCtx, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:   44100,
		ChannelCount: 1,
		Format:       oto.FormatSignedInt16LE,
	})
	if err != nil {
		panic("audio initialization failed: " + err.Error())
	}
	<-ready
	if err := audioCtx.Err(); err != nil {
		panic("audio initialization failed: " + err.Error())
	}

	a := app.New()
	a.Settings().SetTheme(chordProgTheme{})

	w := a.NewWindow("ChordProg — V2.0")
	w.Resize(fyne.NewSize(760, 820))

	homeDir, err := os.UserHomeDir()
	if err != nil {
		homeDir = "."
	}
	exportDir := loadExportDir(homeDir)

	keySelect := widget.NewSelect(noteNames, nil)
	keySelect.SetSelected("C")

	scaleNames := []string{
		"Major", "Natural Minor", "Dorian", "Phrygian", "Lydian",
		"Mixolydian", "Locrian", "Harmonic Minor", "Melodic Minor",
		"Whole Tone", "Neapolitan Minor",
	}
	scaleSelect := widget.NewSelect(scaleNames, nil)
	scaleSelect.SetSelected("Major")

	moodNames := []string{
		"Hopeful", "Bittersweet", "Tender", "Dramatic",
		"Reflective", "Mysterious", "Dreamy", "Restless",
	}
	moodSelect := widget.NewSelect(moodNames, nil)
	moodSelect.SetSelected("Bittersweet")

	styleSelect := widget.NewSelect(
		[]string{"Cinematic", "Wandering", "Minimal", "Arcade"}, nil,
	)
	styleSelect.SetSelected("Cinematic")

	voicingSelect := widget.NewSelect([]string{"Close", "Open", "Wide"}, nil)
	voicingSelect.SetSelected("Close")

	inversionSelect := widget.NewSelect(
		[]string{"Root position", "1st inversion", "2nd inversion", "3rd inversion", "Random inversion"},
		nil,
	)
	inversionSelect.SetSelected("Root position")

	extensionSelect := widget.NewSelect([]string{"Triads", "7ths", "9ths"}, nil)
	extensionSelect.SetSelected("Triads")

	lengthKnob := newKnob("Length", 2, 8, 1, 4, nil)
	surpriseKnob := newKnob("Surprise", 0, 100, 1, 20, nil)
	tempoKnob := newKnob("Tempo", 60, 180, 1, 100, nil)

	referenceHz := 440.0
	microCents := 0.0

	referenceKnob := newKnob("Reference", 400, 480, 1, referenceHz, func(value float64) {
		referenceHz = value
	})
	microKnob := newKnob("Microtuning", -50, 50, 1, microCents, func(value float64) {
		microCents = value
	})

	status := widget.NewLabel("Ready to make some noise.")
	output := widget.NewLabel("Generate a progression to begin.")
	output.Wrapping = fyne.TextWrapWord

	progressionCards := container.NewGridWithColumns(2)
	playhead := widget.NewProgressBar()
	playhead.SetValue(0)

	visualizerBars := make([]*widget.ProgressBar, 12)
	barObjects := make([]fyne.CanvasObject, 0, len(visualizerBars))
	for i := range visualizerBars {
		visualizerBars[i] = widget.NewProgressBar()
		barObjects = append(barObjects, visualizerBars[i])
	}
	visualizer := container.NewGridWithColumns(12, barObjects...)

	board, pianoKeys := newPiano()

	var currentChords []chord
	var currentMu sync.Mutex
	var playerMu sync.Mutex
	var activePlayer *oto.Player
	var cancelPlayback context.CancelFunc

	updateCards := func(chords []chord) {
		progressionCards.RemoveAll()
		for i, c := range chords {
			label := widget.NewLabelWithStyle(
				fmt.Sprintf("%d\n%s\n%s", i+1, c.name, c.roman),
				fyne.TextAlignCenter,
				fyne.TextStyle{Bold: true},
			)
			progressionCards.Add(label)
		}
	}

	generate := func() []chord {
		extension := extensionSelect.Selected
		if extension == "" {
			extension = "Triads"
		}

		chords := buildProgression(
			keySelect.Selected,
			scaleSelect.Selected,
			moodSelect.Selected,
			styleSelect.Selected,
			int(lengthKnob.Value()),
			surpriseKnob.Value()/100,
			extension,
			voicingSelect.Selected,
			inversionSelect.Selected,
		)

		currentMu.Lock()
		currentChords = chords
		currentMu.Unlock()

		names := make([]string, 0, len(chords))
		for _, c := range chords {
			names = append(names, c.name+" ("+c.roman+")")
		}
		output.SetText(strings.Join(names, "  →  "))
		updateCards(chords)
		playhead.SetValue(0)
		return chords
	}

	stopCurrent := func() {
		playerMu.Lock()
		if cancelPlayback != nil {
			cancelPlayback()
			cancelPlayback = nil
		}
		if activePlayer != nil {
			activePlayer.PauseAndStopReading()
			activePlayer = nil
		}
		playerMu.Unlock()

		resetKeyboard(pianoKeys)
		for _, bar := range visualizerBars {
			bar.SetValue(0)
		}
		playhead.SetValue(0)
	}

	// Play a tapped key using the existing PCM synthesizer and tuning.
	playKey := func(key *pianoKey) {
		if key == nil {
			return
		}

		stopCurrent()

		const noteDuration = 700 * time.Millisecond
		pcm := renderChordPCM(
			[]int{48 + key.pc}, // C3 through B3
			referenceHz,
			microCents,
			noteDuration,
		)
		player := audioCtx.NewPlayer(bytes.NewReader(pcm))

		playerMu.Lock()
		activePlayer = player
		playerMu.Unlock()

		key.rect.FillColor = color.NRGBA{R: 255, G: 0, B: 48, A: 255}
		key.rect.Refresh()
		status.SetText("Playing key: " + noteNames[key.pc])
		player.Play()

		go func() {
			time.Sleep(noteDuration)
			player.PauseAndStopReading()

			playerMu.Lock()
			if activePlayer == player {
				activePlayer = nil
			}
			playerMu.Unlock()

			fyne.Do(func() {
				resetKeyboard(pianoKeys)
				status.SetText("Ready to make some noise.")
			})
		}()
	}

	for _, key := range pianoKeys {
		key := key
		key.tap.onTap = func() {
			playKey(key)
		}
	}

	generateButton := widget.NewButton("✦ Generate", func() {
		generate()
		status.SetText("Fresh progression generated!")
	})

	rerollButton := widget.NewButton("⟳ Reroll", func() {
		generate()
		status.SetText("Shuffled into a new direction.")
	})

	playButton := widget.NewButton("▶ Play", func() {
		chords := generate()
		if len(chords) == 0 {
			return
		}

		stopCurrent()
		ctx, cancel := context.WithCancel(context.Background())

		playerMu.Lock()
		cancelPlayback = cancel
		playerMu.Unlock()

		bpm := int(tempoKnob.Value())
		chordDuration := time.Duration(float64(time.Minute) / float64(bpm) * 2)

		var audio bytes.Buffer
		for _, c := range chords {
			audio.Write(renderChordPCM(c.notes, referenceHz, microCents, chordDuration))
		}

		player := audioCtx.NewPlayer(bytes.NewReader(audio.Bytes()))
		playerMu.Lock()
		activePlayer = player
		playerMu.Unlock()
		player.Play()
		status.SetText("Playing — let the pixels dance.")

		go func() {
			for chordIndex, c := range chords {
				if ctx.Err() != nil {
					break
				}

				active := make(map[int]bool)
				for _, midi := range c.notes {
					active[midi%12] = true
				}

				fyne.Do(func() {
					for _, key := range pianoKeys {
						if active[key.pc] {
							key.rect.FillColor = color.NRGBA{R: 255, G: 0, B: 48, A: 255}
						} else if isBlackKey(key.pc) {
							key.rect.FillColor = color.NRGBA{R: 32, G: 26, B: 34, A: 255}
						} else {
							key.rect.FillColor = color.NRGBA{R: 244, G: 241, B: 235, A: 255}
						}
						key.rect.Refresh()
					}
					status.SetText(fmt.Sprintf("Playing chord %d: %s", chordIndex+1, c.name))
				})

				start := time.Now()
				ticker := time.NewTicker(65 * time.Millisecond)
				for {
					select {
					case <-ctx.Done():
						ticker.Stop()
						goto finished
					case now := <-ticker.C:
						elapsed := now.Sub(start)
						progress := float64(chordIndex) / float64(len(chords))
						progress += math.Min(1, float64(elapsed)/float64(chordDuration)) / float64(len(chords))
						phase := float64(now.UnixNano()) / 1e8

						fyne.Do(func() {
							playhead.SetValue(progress)
							for i, bar := range visualizerBars {
								wave := (math.Sin(phase+float64(i)*0.8) + 1) / 2
								bar.SetValue(0.12 + wave*0.82)
							}
						})

						if elapsed >= chordDuration {
							ticker.Stop()
							goto nextChord
						}
					}
				}
			nextChord:
			}

		finished:
			playerMu.Lock()
			wasCanceled := ctx.Err() != nil
			if activePlayer == player {
				activePlayer = nil
			}
			if cancelPlayback != nil {
				cancelPlayback = nil
			}
			playerMu.Unlock()

			player.PauseAndStopReading()
			resetKeyboard(pianoKeys)

			fyne.Do(func() {
				for _, bar := range visualizerBars {
					bar.SetValue(0)
				}
				if wasCanceled {
					status.SetText("Stopped.")
					playhead.SetValue(0)
				} else {
					status.SetText("Done! Make another.")
					playhead.SetValue(1)
				}
			})
		}()
	})

	stopButton := widget.NewButton("■ Stop", func() {
		stopCurrent()
		status.SetText("Stopped.")
	})

	exportButton := widget.NewButton("Export MIDI", func() {
		currentMu.Lock()
		chords := append([]chord(nil), currentChords...)
		currentMu.Unlock()

		if len(chords) == 0 {
			chords = generate()
		}

		filename := makeExportFilename(
			exportDir,
			keySelect.Selected,
			scaleSelect.Selected,
			moodSelect.Selected,
			styleSelect.Selected,
		)
		fullPath := filepath.Join(exportDir, filename)

		if err := os.WriteFile(fullPath, makeMIDI(chords, int(tempoKnob.Value())), 0644); err != nil {
			status.SetText("MIDI export failed: " + err.Error())
			return
		}
		status.SetText("MIDI exported: " + fullPath)
	})

	exportDirLabel := widget.NewLabel(exportDir)
	exportDirLabel.Wrapping = fyne.TextWrapWord

	chooseDirButton := widget.NewButton("Choose export folder…", func() {
		folderDialog := dialog.NewFolderOpen(func(folder fyne.ListableURI, err error) {
			if err != nil {
				dialog.ShowError(err, w)
				return
			}
			if folder == nil {
				return
			}

			selectedDir := folder.Path()
			info, err := os.Stat(selectedDir)
			if err != nil || !info.IsDir() {
				dialog.ShowError(fmt.Errorf("selected path is not a valid directory"), w)
				return
			}
			if err := saveExportDir(selectedDir); err != nil {
				dialog.ShowError(fmt.Errorf("could not save export folder: %w", err), w)
				return
			}

			exportDir = selectedDir
			exportDirLabel.SetText(exportDir)
			status.SetText("Export folder updated.")
		}, w)
		folderDialog.Show()
	})

	boldLabel := func(text string) fyne.CanvasObject {
		return widget.NewLabelWithStyle(
			text,
			fyne.TextAlignLeading,
			fyne.TextStyle{Bold: true},
		)
	}

	generatorContent := container.NewVBox(
		widget.NewLabelWithStyle(
			"CHORDPROG // V2.0",
			fyne.TextAlignLeading,
			fyne.TextStyle{Bold: true},
		),
		widget.NewLabel("Make a mood. Bend the harmony. Let it play."),
		container.NewVBox(
			container.NewVBox(boldLabel("Key"), keySelect),
			container.NewVBox(boldLabel("Scale / mode"), scaleSelect),
			container.NewVBox(boldLabel("Mood"), moodSelect),
			container.NewVBox(boldLabel("Style"), styleSelect),
		),
		container.NewGridWithColumns(3,
			container.NewVBox(boldLabel("Voicing"), voicingSelect),
			container.NewVBox(boldLabel("Inversion"), inversionSelect),
			container.NewVBox(boldLabel("Chord flavor"), extensionSelect),
		),
		boldLabel("Controls"),
		container.NewGridWrap(fyne.NewSize(92, 98),
			lengthKnob,
			surpriseKnob,
			tempoKnob,
			referenceKnob,
			microKnob,
		),
		container.NewGridWrap(fyne.NewSize(140, 40),
			generateButton,
			rerollButton,
			playButton,
			stopButton,
		),
		output,
		progressionCards,
		boldLabel("Playback runway"),
		playhead,
		boldLabel("Pixel pulse"),
		visualizer,
		boldLabel("Piano glow"),
		container.NewCenter(
			container.NewGridWrap(fyne.NewSize(7*48, 112), board),
		),
		status,
		exportButton,
	)

	settingsContent := container.NewVBox(
		boldLabel("SETTINGS"),
		boldLabel("MIDI export folder"),
		exportDirLabel,
		chooseDirButton,
		widget.NewLabel("Exported MIDI files are saved in this folder."),
		widget.NewSeparator(),
		boldLabel("Synth tuning"),
		widget.NewLabel("Adjust Reference and Microtuning with the knobs above."),
		widget.NewLabel("Pitch = reference × equal-tempered note frequency × cents offset."),
	)

	tabs := container.NewAppTabs(
		container.NewTabItem("Generator", container.NewVScroll(generatorContent)),
		container.NewTabItem("Settings", container.NewVScroll(settingsContent)),
	)

	w.SetContent(tabs)
	w.ShowAndRun()
}

