package ui

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"rememos/internal/config"
)

// Semantic adaptive color tokens modeled directly on Memos 26.10+ (warm paper stone + muted slate-blue).
// Every token uses s.LightDark so switching mygo.Theme.SetSource updates the whole UI live.
var (
	colorCanvas      = s.LightDark(s.Hex("#F9F8F6"), s.Hex("#181817"))
	colorSidebar     = s.LightDark(s.Hex("#F7F6F2"), s.Hex("#1E1E1C"))
	colorCard        = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#232320"))
	colorCardSubtle  = s.LightDark(s.Hex("#FAF9F6"), s.Hex("#272724"))
	colorSubtleBg    = s.LightDark(s.Hex("#F1EFEA"), s.Hex("#2B2B27"))
	colorSubtleHover = s.LightDark(s.Hex("#E9E6DF"), s.Hex("#34342F"))
	colorBorder      = s.LightDark(s.Hex("#E9E7E0"), s.Hex("#32322E"))
	colorBorderHover = s.LightDark(s.Hex("#D8D4CA"), s.Hex("#44443E"))
	colorText        = s.LightDark(s.Hex("#1F1F1D"), s.Hex("#EEEDE8"))
	colorTextMuted   = s.LightDark(s.Hex("#6B6A65"), s.Hex("#A1A098"))
	colorTextFaint   = s.LightDark(s.Hex("#9E9C95"), s.Hex("#6F6E67"))

	// Muted slate-blue accent matching Memos 26.10+ Save button, calendar highlights & tag pills.
	colorAccent      = s.LightDark(s.Hex("#5B82B8"), s.Hex("#7BA3D6"))
	colorAccentSoft  = s.LightDark(s.Hex("#8DA7C7"), s.Hex("#56749B"))
	colorAccentHover = s.LightDark(s.Hex("#4B70A4"), s.Hex("#8FB4E2"))
	colorAccentText  = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#111722"))

	// Soft pale-blue tag pills (#E6EFF9 / #3B679E) and calendar active day (#DCE8F6 / #2C5282).
	colorTagBg      = s.LightDark(s.Hex("#E6EFF9"), s.Hex("#243447"))
	colorTagBgHover = s.LightDark(s.Hex("#D6E5F5"), s.Hex("#2E435C"))
	colorTagText    = s.LightDark(s.Hex("#3B679E"), s.Hex("#9BC0EA"))
	colorCalHasBg   = s.LightDark(s.Hex("#DCE8F6"), s.Hex("#25374D"))
	colorCalHasText = s.LightDark(s.Hex("#2C5282"), s.Hex("#A5C7ED"))
	colorCalSelBg   = s.LightDark(s.Hex("#5B82B8"), s.Hex("#7BA3D6"))
	colorCalSelText = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#111722"))

	// 4-step slate-blue calendar heatmap ramp (higher memo count -> deeper blue).
	colorCalL1Bg   = s.LightDark(s.Hex("#E3EDF8"), s.Hex("#213042"))
	colorCalL1Text = s.LightDark(s.Hex("#355C8A"), s.Hex("#9BC0EA"))
	colorCalL2Bg   = s.LightDark(s.Hex("#BED5EE"), s.Hex("#2D4764"))
	colorCalL2Text = s.LightDark(s.Hex("#21436B"), s.Hex("#BAD6F5"))
	colorCalL3Bg   = s.LightDark(s.Hex("#8CB0DB"), s.Hex("#456A94"))
	colorCalL3Text = s.LightDark(s.Hex("#152E4D"), s.Hex("#EAF2FC"))
	colorCalL4Bg   = s.LightDark(s.Hex("#5B82B8"), s.Hex("#7BA3D6"))
	colorCalL4Text = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#111722"))

	colorSuccess     = s.LightDark(s.Hex("#2F7D57"), s.Hex("#52B788"))
	colorSuccessBg   = s.LightDark(s.Hex("#EAF6F0"), s.Hex("#183326"))
	colorDanger      = s.LightDark(s.Hex("#C93B3B"), s.Hex("#F07171"))
	colorDangerBg    = s.LightDark(s.Hex("#FCEEEE"), s.Hex("#3A1D1E"))
	colorActiveNavBg = s.LightDark(s.Hex("#EAE7E0"), s.Hex("#2E2E2A"))

	// Code & markdown surface tokens
	colorCodeBg      = s.LightDark(s.Hex("#F3F1EC"), s.Hex("#2B2B27"))
	colorCodeBlockBg = s.LightDark(s.Hex("#F6F5F0"), s.Hex("#1B1B19"))
)

// Reusable style bundles for Memos's flat, hairline-bordered editorial cards and controls.
var (
	styleCard = s.Of(
		s.Width(s.Fill),
		s.Padding(16, 20),
		s.Gap(10),
		s.Background(colorCard),
		s.BorderWidth(1),
		s.BorderColor(colorBorder),
		s.Radius(12),
	)

	styleComposerCard = s.Of(
		s.Width(s.Fill),
		s.Padding(14, 18),
		s.Gap(10),
		s.Background(colorCard),
		s.BorderWidth(1),
		s.BorderColor(colorBorder),
		s.Radius(12),
	)

	styleIconButton = s.Of(
		s.Padding(6),
		s.Radius(7),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.TextColor(colorTextMuted),
		s.Background(s.Hex("#00000000")),
		s.Hover(s.Background(colorSubtleHover), s.TextColor(colorText)),
	)

	styleGhostButton = s.Of(
		s.Padding(5, 10),
		s.Radius(7),
		s.TextColor(colorTextMuted),
		s.Background(s.Hex("#00000000")),
		s.Hover(s.Background(colorSubtleHover), s.TextColor(colorText)),
	)

	styleSecondaryButton = s.Of(
		s.Padding(6, 12),
		s.Radius(8),
		s.TextColor(colorText),
		s.Background(colorSubtleBg),
		s.BorderWidth(1),
		s.BorderColor(colorBorder),
		s.Hover(s.Background(colorSubtleHover)),
	)

	stylePillButton = s.Of(
		s.Padding(2, 9),
		s.Radius(999),
		s.TextColor(colorTagText),
		s.Background(colorTagBg),
		s.Hover(s.Background(colorTagBgHover)),
	)

	styleSaveButton = s.Of(
		s.Padding(6, 16),
		s.Radius(8),
		s.FontWeight(s.Medium),
		s.Background(colorAccentSoft),
		s.TextColor(colorAccentText),
		s.Hover(s.Background(colorAccent)),
	)

	styleAccentButton = s.Of(
		s.Padding(7, 16),
		s.Radius(8),
		s.FontWeight(s.Medium),
		s.Background(colorAccent),
		s.TextColor(colorAccentText),
		s.Hover(s.Background(colorAccentHover)),
	)
)

// ApplyThemeSource synchronizes MyGo's native window & palette appearance with config.
func ApplyThemeSource(mode config.ThemeMode) {
	switch mode {
	case config.ThemeDark:
		mygo.Theme.SetSource(mygo.ThemeDark)
	case config.ThemeLight:
		mygo.Theme.SetSource(mygo.ThemeLight)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}
