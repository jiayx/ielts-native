package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/jiayx/prep9/internal/state"
)

// modernAppTheme returns a clean, modern macOS-native light theme (Linear / Craft / Apple aesthetic).
func modernAppTheme() *ui.Theme {
	t := *ui.LightTheme()
	t.Background = ui.Hex("#f5f6f8")
	t.Surface = ui.Hex("#ffffff")
	t.SurfaceHover = ui.Hex("#f1f4f9")
	t.SurfacePressed = ui.Hex("#e5eaf2")
	t.Border = ui.Hex("#e2e6ee")
	t.Text = ui.Hex("#0f172a")
	t.TextMuted = ui.Hex("#64748b")
	t.Accent = ui.Hex("#2563eb")
	t.AccentHover = ui.Hex("#1d4ed8")
	t.AccentPressed = ui.Hex("#1e40af")
	t.AccentText = ui.Hex("#ffffff")
	t.InactiveAccent = ui.Hex("#94a3b8")
	t.Danger = ui.Hex("#dc2626")
	t.Success = ui.Hex("#16a34a")
	t.Warning = ui.Hex("#d97706")
	t.Selection = ui.RGBA(37, 99, 235, 0.22)
	t.Focus = ui.Hex("#3b82f6")
	t.Radius = 8
	t.Spacing = 4
	t.FontSize = 13.5
	t.Scrollbar = ui.RGBA(15, 23, 42, 0.20)
	return &t
}

// modernDarkTheme returns a clean macOS-native dark theme for Home / Library / Store / Review.
func modernDarkTheme() *ui.Theme {
	t := *ui.DarkTheme()
	t.Background = ui.Hex("#0f172a")
	t.Surface = ui.Hex("#1e293b")
	t.SurfaceHover = ui.Hex("#263449")
	t.SurfacePressed = ui.Hex("#334155")
	t.Border = ui.Hex("#334155")
	t.Text = ui.Hex("#f1f5f9")
	t.TextMuted = ui.Hex("#94a3b8")
	t.Accent = ui.Hex("#3b82f6")
	t.AccentHover = ui.Hex("#2563eb")
	t.AccentPressed = ui.Hex("#1d4ed8")
	t.AccentText = ui.Hex("#ffffff")
	t.InactiveAccent = ui.Hex("#64748b")
	t.Danger = ui.Hex("#f87171")
	t.Success = ui.Hex("#4ade80")
	t.Warning = ui.Hex("#fbbf24")
	t.Selection = ui.RGBA(59, 130, 246, 0.35)
	t.Focus = ui.Hex("#60a5fa")
	t.Radius = 8
	t.Spacing = 4
	t.FontSize = 13.5
	t.Scrollbar = ui.RGBA(241, 245, 249, 0.22)
	return &t
}

func appThemeFor(mode state.ThemeMode) *ui.Theme {
	if mode == state.ThemeDark {
		return modernDarkTheme()
	}
	return modernAppTheme()
}

// WorkspacePalette provides semantic light/dark color tokens for all workspace & review views.
type WorkspacePalette struct {
	IsDark        bool
	SubtleBg      ui.Color
	SubtleBdr     ui.Color
	Divider       ui.Color
	RowHover      ui.Color
	ChipBg        ui.Color
	ChipFg        ui.Color
	BlueBg        ui.Color
	BlueFg        ui.Color
	BlueBdr       ui.Color
	GreenBg       ui.Color
	GreenFg       ui.Color
	GreenBdr      ui.Color
	RedBg         ui.Color
	RedFg         ui.Color
	RedBdr        ui.Color
	AmberBg       ui.Color
	AmberFg       ui.Color
	AmberBdr      ui.Color
	FocusCardBg   ui.Color
	FocusCardBdr  ui.Color
	BodyText      ui.Color
	SecondaryText ui.Color
	EvBg          ui.Color
	EvFg          ui.Color
	EvFocusBg     ui.Color
	EvFocusFg     ui.Color
	EvBadgeBg     ui.Color
	EvBadgeFg     ui.Color
}

func workspacePalette(c *ui.Context) WorkspacePalette {
	t := c.Theme()
	if t.Background.R < 60 {
		return WorkspacePalette{
			IsDark:        true,
			SubtleBg:      ui.Hex("#162032"),
			SubtleBdr:     ui.Hex("#293548"),
			Divider:       ui.Hex("#293548"),
			RowHover:      ui.Hex("#243247"),
			ChipBg:        ui.Hex("#263449"),
			ChipFg:        ui.Hex("#cbd5e1"),
			BlueBg:        ui.Hex("#1e3a5f"),
			BlueFg:        ui.Hex("#93c5fd"),
			BlueBdr:       ui.Hex("#2b4d7e"),
			GreenBg:       ui.Hex("#0f2e24"),
			GreenFg:       ui.Hex("#6ee7b7"),
			GreenBdr:      ui.Hex("#14532d"),
			RedBg:         ui.Hex("#3b1518"),
			RedFg:         ui.Hex("#fca5a5"),
			RedBdr:        ui.Hex("#7f1d1d"),
			AmberBg:       ui.Hex("#33250b"),
			AmberFg:       ui.Hex("#fcd34d"),
			AmberBdr:      ui.Hex("#78350f"),
			FocusCardBg:   ui.Hex("#17253d"),
			FocusCardBdr:  ui.Hex("#60a5fa"),
			BodyText:      ui.Hex("#e2e8f0"),
			SecondaryText: ui.Hex("#cbd5e1"),
			EvBg:          ui.Hex("#4d3808"),
			EvFg:          ui.Hex("#fef08a"),
			EvFocusBg:     ui.Hex("#1d4ed8"),
			EvFocusFg:     ui.Hex("#ffffff"),
			EvBadgeBg:     ui.Hex("#78350f"),
			EvBadgeFg:     ui.Hex("#fde68a"),
		}
	}
	return WorkspacePalette{
		IsDark:        false,
		SubtleBg:      ui.Hex("#f8fafc"),
		SubtleBdr:     ui.Hex("#e2e8f0"),
		Divider:       ui.Hex("#eef1f6"),
		RowHover:      ui.Hex("#f8fafc"),
		ChipBg:        ui.Hex("#f1f5f9"),
		ChipFg:        ui.Hex("#475569"),
		BlueBg:        ui.Hex("#eff6ff"),
		BlueFg:        ui.Hex("#1d4ed8"),
		BlueBdr:       ui.Hex("#dbeafe"),
		GreenBg:       ui.Hex("#ecfdf5"),
		GreenFg:       ui.Hex("#047857"),
		GreenBdr:      ui.Hex("#bbf7d0"),
		RedBg:         ui.Hex("#fef2f2"),
		RedFg:         ui.Hex("#dc2626"),
		RedBdr:        ui.Hex("#fecaca"),
		AmberBg:       ui.Hex("#fffbeb"),
		AmberFg:       ui.Hex("#b45309"),
		AmberBdr:      ui.Hex("#fde68a"),
		FocusCardBg:   ui.Hex("#f8fbff"),
		FocusCardBdr:  ui.Hex("#2563eb"),
		BodyText:      ui.Hex("#1e293b"),
		SecondaryText: ui.Hex("#334155"),
		EvBg:          ui.Hex("#fef08a"),
		EvFg:          ui.Hex("#713f12"),
		EvFocusBg:     ui.Hex("#dbeafe"),
		EvFocusFg:     ui.Hex("#1e3a8a"),
		EvBadgeBg:     ui.Hex("#fde68a"),
		EvBadgeFg:     ui.Hex("#92400e"),
	}
}

// ExamPalette holds the pixel-exact Official Inspera color tokens for all 3 contrast modes.
type ExamPalette struct {
	Surface        ui.Color
	SurfaceAlt     ui.Color
	PartBannerBg   ui.Color
	PartBannerBdr  ui.Color
	Border         ui.Color
	BorderStrong   ui.Color
	Text           ui.Color
	TextSecondary  ui.Color
	TextMuted      ui.Color
	BrandRed       ui.Color
	ActiveBlue     ui.Color
	SelectedRowBg  ui.Color
	SelectedRowFg  ui.Color
	AttemptedGreen ui.Color
	UnattemptedBar ui.Color
	HighlightBg    ui.Color
	HighlightFg    ui.Color
	NoteBg         ui.Color
	NoteFg         ui.Color
	OverlapBg      ui.Color
	OverlapFg      ui.Color
	SubmitTileBg   ui.Color
	InputBg        ui.Color
	AlertRed       ui.Color
}

func paletteFor(mode state.ContrastMode) ExamPalette {
	switch mode {
	case state.ContrastWhiteOnBlack:
		return ExamPalette{
			Surface:        ui.Hex("#0d0d0d"),
			SurfaceAlt:     ui.Hex("#171717"),
			PartBannerBg:   ui.Hex("#1a1a1a"),
			PartBannerBdr:  ui.Hex("#444444"),
			Border:         ui.Hex("#444444"),
			BorderStrong:   ui.Hex("#888888"),
			Text:           ui.Hex("#ffffff"),
			TextSecondary:  ui.Hex("#cbd5e1"),
			TextMuted:      ui.Hex("#94a3b8"),
			BrandRed:       ui.Hex("#ef4444"),
			ActiveBlue:     ui.Hex("#38bdf8"),
			SelectedRowBg:  ui.Hex("#1e3a5f"),
			SelectedRowFg:  ui.Hex("#ffffff"),
			AttemptedGreen: ui.Hex("#22c55e"),
			UnattemptedBar: ui.Hex("#475569"),
			HighlightBg:    ui.Hex("#5c5100"),
			HighlightFg:    ui.Hex("#ffffff"),
			NoteBg:         ui.Hex("#2b52c6"),
			NoteFg:         ui.Hex("#ffffff"),
			OverlapBg:      ui.Hex("#ed7df8"),
			OverlapFg:      ui.Hex("#000000"),
			SubmitTileBg:   ui.Hex("#1f1f1f"),
			InputBg:        ui.Hex("#000000"),
			AlertRed:       ui.Hex("#f87171"),
		}
	case state.ContrastYellowOnBlack:
		return ExamPalette{
			Surface:        ui.Hex("#0a0a00"),
			SurfaceAlt:     ui.Hex("#161600"),
			PartBannerBg:   ui.Hex("#1a1a00"),
			PartBannerBdr:  ui.Hex("#7c7200"),
			Border:         ui.Hex("#7c7200"),
			BorderStrong:   ui.Hex("#d4c400"),
			Text:           ui.Hex("#ffeb3b"),
			TextSecondary:  ui.Hex("#fff176"),
			TextMuted:      ui.Hex("#fbc02d"),
			BrandRed:       ui.Hex("#ffeb3b"),
			ActiveBlue:     ui.Hex("#ffffff"),
			SelectedRowBg:  ui.Hex("#3d3800"),
			SelectedRowFg:  ui.Hex("#ffeb3b"),
			AttemptedGreen: ui.Hex("#a3e635"),
			UnattemptedBar: ui.Hex("#665e00"),
			HighlightBg:    ui.Hex("#5c5100"),
			HighlightFg:    ui.Hex("#ffffff"),
			NoteBg:         ui.Hex("#2b52c6"),
			NoteFg:         ui.Hex("#ffffff"),
			OverlapBg:      ui.Hex("#ed7df8"),
			OverlapFg:      ui.Hex("#000000"),
			SubmitTileBg:   ui.Hex("#1c1a00"),
			InputBg:        ui.Hex("#000000"),
			AlertRed:       ui.Hex("#f87171"),
		}
	default:
		// Official Inspera "Black on white" — pixel-sampled from live demo-ielts.inspera.com/player/
		return ExamPalette{
			Surface:        ui.Hex("#ffffff"),
			SurfaceAlt:     ui.Hex("#f8fafc"),
			PartBannerBg:   ui.Hex("#f1f2ec"),
			PartBannerBdr:  ui.Hex("#d5d7d0"),
			Border:         ui.Hex("#d8d8d8"),
			BorderStrong:   ui.Hex("#888888"),
			Text:           ui.Hex("#111827"),
			TextSecondary:  ui.Hex("#475569"),
			TextMuted:      ui.Hex("#64748b"),
			BrandRed:       ui.Hex("#e31837"),
			ActiveBlue:     ui.Hex("#2b52c6"),
			SelectedRowBg:  ui.Hex("#bfd7ed"),
			SelectedRowFg:  ui.Hex("#111827"),
			AttemptedGreen: ui.Hex("#16a34a"),
			UnattemptedBar: ui.Hex("#d1d5db"),
			HighlightBg:    ui.Hex("#754e5a"),
			HighlightFg:    ui.Hex("#ffffff"),
			NoteBg:         ui.Hex("#2b52c6"),
			NoteFg:         ui.Hex("#ffffff"),
			OverlapBg:      ui.Hex("#ed7df8"),
			OverlapFg:      ui.Hex("#000000"),
			SubmitTileBg:   ui.Hex("#ebebeb"),
			InputBg:        ui.Hex("#ffffff"),
			AlertRed:       ui.Hex("#dc2626"),
		}
	}
}

func baseFontSize(size state.TextSizeMode) float32 {
	switch size {
	case state.TextSizeLarge:
		return 18.5
	case state.TextSizeExtraLarge:
		return 22
	default:
		return 16
	}
}
