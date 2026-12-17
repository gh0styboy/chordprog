from pathlib import Path

path = Path("main.go")
source = path.read_text()

replacements = [
    (
        "progressionCards := container.NewGridWithColumns(4)",
        "progressionCards := container.NewGridWithColumns(2)",
    ),
    (
        '''container.NewGridWithColumns(4,
			container.NewVBox(boldLabel("Key"), keySelect),
			container.NewVBox(boldLabel("Scale / mode"), scaleSelect),
			container.NewVBox(boldLabel("Mood"), moodSelect),
			container.NewVBox(boldLabel("Style"), styleSelect),
		)''',
        '''container.NewVBox(
			container.NewVBox(boldLabel("Key"), keySelect),
			container.NewVBox(boldLabel("Scale / mode"), scaleSelect),
			container.NewVBox(boldLabel("Mood"), moodSelect),
			container.NewVBox(boldLabel("Style"), styleSelect),
		)''',
    ),
    (
        '''container.NewGridWithColumns(5,
			lengthKnob,
			surpriseKnob,
			tempoKnob,
			referenceKnob,
			microKnob,
		)''',
        '''container.NewGridWrap(fyne.NewSize(92, 98),
			lengthKnob,
			surpriseKnob,
			tempoKnob,
			referenceKnob,
			microKnob,
		)''',
    ),
    (
        "container.NewHBox(generateButton, rerollButton, playButton, stopButton)",
        '''container.NewGridWrap(fyne.NewSize(140, 40),
			generateButton,
			rerollButton,
			playButton,
			stopButton,
		)''',
    ),
    (
        '''tabs := container.NewAppTabs(
		container.NewTabItem("Generator", generatorContent),
		container.NewTabItem("Settings", settingsContent),
	)''',
        '''tabs := container.NewAppTabs(
		container.NewTabItem("Generator", container.NewVScroll(generatorContent)),
		container.NewTabItem("Settings", container.NewVScroll(settingsContent)),
	)''',
    ),
]

for old, new in replacements:
    count = source.count(old)
    if count != 1:
        raise SystemExit(f"Expected one match, found {count}:\n{old}")
    source = source.replace(old, new, 1)

path.write_text(source)
print("Updated main.go")

