package site

import (
	"context"
	"fmt"
	"html/template"
	"time"

	"misk-club-bot/internal/store"
	"misk-club-bot/internal/texts"
)

type posterView struct {
	ID     int64
	Width  int64
	Height int64
	Cover  bool
}

type meetingView struct {
	Slug            string
	Title           string
	Description     string
	DescriptionHTML template.HTML
	Date            string
	DateNumeric     string
	DayMonth        string
	Year            string
	Weekday         string
	Time            string
	TimeISO         string
	Place           string
	Topics          []string
	TopicsShort     string
	Poster          posterView
	Cancelled       bool
	Past            bool
	Status          string
	URL             string
	// Link — адрес строки архива: страница сайта или экран Mini App.
	Link string
	// Number — порядковый номер встречи в архиве, начиная с самой ранней.
	Number int
	// YearBreak отмечает первую в списке встречу своего года.
	YearBreak bool
}

// homeArchivePreview — сколько прошедших встреч показывает главная.
const homeArchivePreview = 3

type homePage struct {
	Title           string
	Description     string
	Canonical       string
	CSS             template.CSS
	PageHeading     string
	FooterText      string
	TopicsHeading   string
	JoinText        string
	JoinURL         string
	BotURL          string
	ArchiveLinkText string
	WaitingText     string
	ArchiveHeading  string
	NoTopics        string
	Next            *meetingView
	// Seasonal — праздничная пасхалка; только когда нет предстоящей встречи.
	Seasonal *seasonalPersona
	// Recent — превью архива: последние прошедшие встречи.
	Recent  []meetingView
	OGImage string
	JSONLD  template.JS
}

type archivePage struct {
	Title       string
	Description string
	Canonical   string
	CSS         template.CSS
	Heading     string
	Empty       string
	NoTopics    string
	FooterText  string
	Meetings    []meetingView
	OGImage     string
	JSONLD      template.JS
}

type meetingPage struct {
	Title         string
	Description   string
	Canonical     string
	CSS           template.CSS
	Meeting       meetingView
	TimeHeading   string
	PlaceHeading  string
	TopicsHeading string
	BackText      string
	FooterText    string
	OGImage       string
	JSONLD        template.JS
}

type simplePage struct {
	Title       string
	Description string
	Canonical   string
	CSS         template.CSS
	Heading     string
	BackText    string
	FooterText  string
	OGImage     string
	JSONLD      template.JS
}

// appTexts — подписи Mini App, загруженные из версионируемых шаблонов.
type appTexts struct {
	NavLabel         string
	NavAfisha        string
	NavArchive       string
	NavGames         string
	NavMe            string
	ArchiveHeading   string
	NoTopics         string
	TimeHeading      string
	PlaceHeading     string
	TopicsHeading    string
	BackText         string
	ApplyText        string
	WaitingText      string
	ArchiveEmpty     string
	MeHeading        string
	GuestText        string
	CheckingText     string
	TelegramText     string
	ExpiredText      string
	AuthErrorText    string
	MemberText       string
	OwnerText        string
	AdminText        string
	NonMemberText    string
	RsvpTitle        string
	ResultsTitle     string
	UnauthorizedText string

	RsvpStateYes       string
	RsvpStateNo        string
	RsvpStateNone      string
	RsvpStateWithdrawn string
	RsvpStateRemoved   string
	SurveyOpen         string
	SurveyLink         string
	ResultsEmpty       string
	SummaryLocked      string

	MeSurveyTitle     string
	MeAttended        string
	MeAnswerAccepted  string
	MeRatingLabel     string
	MeVotesLabel      string
	MeVotesCount      string
	MeAllResults      string
	MeResultsWaiting  string
	MeResultsNone     string
	MeResultsNoneNote string
	MeResultsError    string
	MeBack            string

	SurveyTitle            string
	SurveyHeading          string
	SurveyChecking         string
	SurveyTelegram         string
	SurveyExpired          string
	SurveyError            string
	SurveyClosed           string
	SurveyAccepted         string
	SurveyMemberRequired   string
	SurveyAttendance       string
	SurveyTopicsLabel      string
	SurveyRatingLabel      string
	SurveyCommentLabel     string
	SurveySubmit           string
	SurveySending          string
	SurveyValidationTopics string
	SurveyValidationRating string
	SurveyTooLarge         string
	SurveySummaryTitle     string
	SurveySummaryTopics    string
	SurveySummaryRating    string
	SurveySummaryLocked    string

	PostgenTitle                     string
	PostgenDescription               string
	PostgenHeading                   string
	PostgenSearchHeading             string
	PostgenQueryLabel                string
	PostgenQueryPlaceholder          string
	PostgenSearchSubmit              string
	PostgenMoreSubmit                string
	PostgenSuggestionsLabel          string
	PostgenSuggestionEngraving       string
	PostgenSuggestionEtching         string
	PostgenSuggestionPlate           string
	PostgenSuggestionWoodcut         string
	PostgenSuggestionPhoto           string
	PostgenQueryRequired             string
	PostgenLoading                   string
	PostgenEmpty                     string
	PostgenRateLimited               string
	PostgenSearchError               string
	PostgenPick                      string
	PostgenImageLoading              string
	PostgenImageError                string
	PostgenZoomLabel                 string
	PostgenPresetPale                string
	PostgenPresetDark                string
	PostgenBlackLabel                string
	PostgenWhiteLabel                string
	PostgenPreviewHeading            string
	PostgenPreviewTitle              string
	PostgenCreditHeading             string
	PostgenCreditEmpty               string
	PostgenCopy                      string
	PostgenCopied                    string
	PostgenCopyError                 string
	PostgenDownload                  string
	PostgenInkLabel                  string
	PostgenInkRed                    string
	PostgenInkMix                    string
	PostgenSourceHeading             string
	PostgenLinkLabel                 string
	PostgenLinkPlaceholder           string
	PostgenLinkOpen                  string
	PostgenLinkInvalid               string
	PostgenLinkNotFound              string
	PostgenLinkLicense               string
	PostgenFileLabel                 string
	PostgenFileHint                  string
	PostgenCreditLocal               string
	PostgenNetworkError              string
	PostgenRotate                    string
	PostgenFlip                      string
	PostgenToneHeading               string
	PostgenPresetPhoto               string
	PostgenUserPresetsLabel          string
	PostgenPresetApply               string
	PostgenPresetDelete              string
	PostgenPresetName                string
	PostgenPresetSave                string
	PostgenChannelLabel              string
	PostgenChannelLuma               string
	PostgenChannelR                  string
	PostgenChannelG                  string
	PostgenChannelB                  string
	PostgenInvert                    string
	PostgenHistogramLabel            string
	PostgenGammaLabel                string
	PostgenAuto                      string
	PostgenCleanHeading              string
	PostgenBlurLabel                 string
	PostgenLocalLabel                string
	PostgenKnockLabel                string
	PostgenOff                       string
	PostgenRasterHeading             string
	PostgenDitherLabel               string
	PostgenDitherO2x2                string
	PostgenDitherO4x4                string
	PostgenDitherO8x8                string
	PostgenDitherH4x4a               string
	PostgenDitherH6x6a               string
	PostgenDitherH8x8a               string
	PostgenDitherThreshold           string
	PostgenDitherAtkinson            string
	PostgenDitherFs                  string
	PostgenGrainLabel                string
	PostgenSpeckLabel                string
	PostgenYellowTone                string
	PostgenYellowWarm                string
	PostgenYellowSplitLabel          string
	PostgenCompare                   string
	PostgenCopyLink                  string
	PostgenExportHeading             string
	PostgenFormatLabel               string
	PostgenFormat2x3                 string
	PostgenFormat1x1                 string
	PostgenPreviewTGHeading          string
	PostgenPreviewTGTitleLabel       string
	PostgenPreviewTGTitlePlaceholder string
	PostgenDragHint                  string
	PostgenStageEmpty                string
	PostgenStageLabel                string
	PostgenResetCropShort            string
	PostgenReadoutGrain              string
	PostgenReadoutRaster             string
	PostgenReadoutInk                string
	PostgenInvertOn                  string
	PostgenInvertOff                 string

	GamesTitle           string
	GamesHeading         string
	GamesBanner          string
	GamesPlay            string
	KnowledgeTitle       string
	KnowledgeHeading     string
	GameLoading          string
	GameRetry            string
	GameNetworkError     string
	GameExpired          string
	GameMemberRequired   string
	GameTelegramRequired string
	GameEmpty            string
	GameBest             string
	GameNoScore          string
	GameLevelRunError    string
	GameFinishError      string
	GameFinishRetry      string
	GameScoreLabel       string
	GameLineLabel        string
	GameSoundToggle      string
	GameResultHeading    string
	GameOf               string
	GameTableHeading     string
	GameRank             string
	GameTableScore       string
	GamePlayAgain        string
	GameBackLevels       string
	GameLevelLabel       string
	GameLinesCount       string
	GameStart            string
	GameReplay           string
	GameMiss             string
	GameRecord           string
	GameNext             string
	GameNameHeading      string
	GameNameDone         string
	GameNameError        string
	GameNameErase        string
	GameNameSlot         string
}

type appPage struct {
	appTexts
	Title       string
	Active      string
	AppCSS      template.CSS
	AppJS       string
	PersonaJS   string
	GameJS      string
	BannerLeft  gameBannerPersona
	BannerRight gameBannerPersona
	// TutorialAlways — вне прода обучение в игре показывается при каждом запуске.
	TutorialAlways bool
	ApplyURL       string
	PosterAlt      string
	FallbackName   string
	Next           *meetingView
	// Seasonal — праздничная пасхалка; только когда нет предстоящей встречи.
	Seasonal *seasonalPersona
	Meetings []meetingView
	Meeting  *meetingView
	SurveyID int64
}

// gameBannerPersona — готовая картинка и подпись персонажа баннера раздела «Игры».
type gameBannerPersona struct {
	Still string
	Alt   string
}

// gameBannerCast — пара персонажей баннера раздела «Игры»: слева и справа.
var gameBannerCast = [2]string{"burroughs", "mission"}

func (s *Server) gameBanner(ctx context.Context) ([2]gameBannerPersona, error) {
	var out [2]gameBannerPersona
	for index, slug := range gameBannerCast {
		asset, ok := s.personaAssets[slug]
		if !ok {
			return out, fmt.Errorf("persona %q is missing from catalog", slug)
		}
		alt, err := s.text(ctx, "persona."+slug+".alt", nil)
		if err != nil {
			return out, err
		}
		out[index] = gameBannerPersona{Still: asset.Still, Alt: alt}
	}
	return out, nil
}

// appTextFields связывает ключи шаблонов Mini App с полями представления.
func (s *Server) loadAppTexts(ctx context.Context) (appTexts, error) {
	var texts appTexts
	fields := []struct {
		key string
		dst *string
	}{
		{"site.miniapp.nav.label", &texts.NavLabel},
		{"site.miniapp.nav.afisha", &texts.NavAfisha},
		{"site.miniapp.nav.archive", &texts.NavArchive},
		{"site.miniapp.nav.games", &texts.NavGames},
		{"site.miniapp.nav.me", &texts.NavMe},
		{"site.archive_heading", &texts.ArchiveHeading},
		{"site.archive.no_topics", &texts.NoTopics},
		{"site.time_heading", &texts.TimeHeading},
		{"site.place_heading", &texts.PlaceHeading},
		{"site.topics_heading", &texts.TopicsHeading},
		{"site.back_archive_text", &texts.BackText},
		{"site.miniapp.apply", &texts.ApplyText},
		{"site.miniapp.unauthorized", &texts.UnauthorizedText},
		{"site.waiting_link_text", &texts.WaitingText},
		{"site.archive.empty", &texts.ArchiveEmpty},
		{"site.miniapp.me.heading", &texts.MeHeading},
		{"site.miniapp.me.guest", &texts.GuestText},
		{"site.miniapp.me.checking", &texts.CheckingText},
		{"site.miniapp.me.telegram_required", &texts.TelegramText},
		{"site.miniapp.me.auth_expired", &texts.ExpiredText},
		{"site.miniapp.me.auth_error", &texts.AuthErrorText},
		{"site.miniapp.me.member", &texts.MemberText},
		{"site.miniapp.me.owner", &texts.OwnerText},
		{"site.miniapp.me.admin", &texts.AdminText},
		{"site.miniapp.me.nonmember", &texts.NonMemberText},
		{"site.miniapp.me.rsvp_title", &texts.RsvpTitle},
		{"site.miniapp.me.results_title", &texts.ResultsTitle},
		{"site.miniapp.me.rsvp_state_yes", &texts.RsvpStateYes},
		{"site.miniapp.me.rsvp_state_no", &texts.RsvpStateNo},
		{"site.miniapp.me.rsvp_state_none", &texts.RsvpStateNone},
		{"site.miniapp.me.rsvp_state_withdrawn", &texts.RsvpStateWithdrawn},
		{"site.miniapp.me.rsvp_state_removed", &texts.RsvpStateRemoved},
		{"site.miniapp.me.survey_open", &texts.SurveyOpen},
		{"site.miniapp.me.survey_link", &texts.SurveyLink},
		{"site.miniapp.me.results_empty", &texts.ResultsEmpty},
		{"site.miniapp.me.survey_title", &texts.MeSurveyTitle},
		{"site.miniapp.me.attended", &texts.MeAttended},
		{"site.miniapp.me.answer_accepted", &texts.MeAnswerAccepted},
		{"site.miniapp.me.rating_label", &texts.MeRatingLabel},
		{"site.miniapp.me.votes_label", &texts.MeVotesLabel},
		{"site.miniapp.me.votes_count", &texts.MeVotesCount},
		{"site.miniapp.me.all_results", &texts.MeAllResults},
		{"site.miniapp.me.results_waiting", &texts.MeResultsWaiting},
		{"site.miniapp.me.results_none", &texts.MeResultsNone},
		{"site.miniapp.me.results_none_note", &texts.MeResultsNoneNote},
		{"site.miniapp.me.results_error", &texts.MeResultsError},
		{"site.miniapp.me.back", &texts.MeBack},
		{"site.miniapp.me.summary_locked", &texts.SummaryLocked},
		{"site.miniapp.survey.title", &texts.SurveyTitle},
		{"site.miniapp.survey.heading", &texts.SurveyHeading},
		{"site.miniapp.survey.checking", &texts.SurveyChecking},
		{"site.miniapp.survey.telegram_required", &texts.SurveyTelegram},
		{"site.miniapp.survey.expired", &texts.SurveyExpired},
		{"site.miniapp.survey.error", &texts.SurveyError},
		{"site.miniapp.survey.closed", &texts.SurveyClosed},
		{"site.miniapp.survey.accepted", &texts.SurveyAccepted},
		{"site.miniapp.survey.member_required", &texts.SurveyMemberRequired},
		{"site.miniapp.survey.attendance_required", &texts.SurveyAttendance},
		{"site.miniapp.survey.topics_label", &texts.SurveyTopicsLabel},
		{"site.miniapp.survey.rating_label", &texts.SurveyRatingLabel},
		{"site.miniapp.survey.comment_label", &texts.SurveyCommentLabel},
		{"site.miniapp.survey.submit", &texts.SurveySubmit},
		{"site.miniapp.survey.sending", &texts.SurveySending},
		{"site.miniapp.survey.validation_topics", &texts.SurveyValidationTopics},
		{"site.miniapp.survey.validation_rating", &texts.SurveyValidationRating},
		{"site.miniapp.survey.too_large", &texts.SurveyTooLarge},
		{"site.miniapp.survey.summary_title", &texts.SurveySummaryTitle},
		{"site.miniapp.survey.summary_topics", &texts.SurveySummaryTopics},
		{"site.miniapp.survey.summary_locked", &texts.SurveySummaryLocked},
		{"site.postgen.title", &texts.PostgenTitle},
		{"site.postgen.description", &texts.PostgenDescription},
		{"site.postgen.heading", &texts.PostgenHeading},
		{"site.postgen.search_heading", &texts.PostgenSearchHeading},
		{"site.postgen.query_label", &texts.PostgenQueryLabel},
		{"site.postgen.query_placeholder", &texts.PostgenQueryPlaceholder},
		{"site.postgen.search_submit", &texts.PostgenSearchSubmit},
		{"site.postgen.more_submit", &texts.PostgenMoreSubmit},
		{"site.postgen.suggestions_label", &texts.PostgenSuggestionsLabel},
		{"site.postgen.suggestion_engraving", &texts.PostgenSuggestionEngraving},
		{"site.postgen.suggestion_etching", &texts.PostgenSuggestionEtching},
		{"site.postgen.suggestion_plate", &texts.PostgenSuggestionPlate},
		{"site.postgen.suggestion_woodcut", &texts.PostgenSuggestionWoodcut},
		{"site.postgen.suggestion_photo", &texts.PostgenSuggestionPhoto},
		{"site.postgen.query_required", &texts.PostgenQueryRequired},
		{"site.postgen.loading", &texts.PostgenLoading},
		{"site.postgen.empty", &texts.PostgenEmpty},
		{"site.postgen.rate_limited", &texts.PostgenRateLimited},
		{"site.postgen.search_error", &texts.PostgenSearchError},
		{"site.postgen.pick", &texts.PostgenPick},
		{"site.postgen.image_loading", &texts.PostgenImageLoading},
		{"site.postgen.image_error", &texts.PostgenImageError},
		{"site.postgen.zoom_label", &texts.PostgenZoomLabel},
		{"site.postgen.preset_pale", &texts.PostgenPresetPale},
		{"site.postgen.preset_dark", &texts.PostgenPresetDark},
		{"site.postgen.black_label", &texts.PostgenBlackLabel},
		{"site.postgen.white_label", &texts.PostgenWhiteLabel},
		{"site.postgen.preview_heading", &texts.PostgenPreviewHeading},
		{"site.postgen.preview_title", &texts.PostgenPreviewTitle},
		{"site.postgen.credit_heading", &texts.PostgenCreditHeading},
		{"site.postgen.credit_empty", &texts.PostgenCreditEmpty},
		{"site.postgen.copy", &texts.PostgenCopy},
		{"site.postgen.copied", &texts.PostgenCopied},
		{"site.postgen.copy_error", &texts.PostgenCopyError},
		{"site.postgen.download", &texts.PostgenDownload},
		{"site.postgen.ink_label", &texts.PostgenInkLabel},
		{"site.postgen.ink_red", &texts.PostgenInkRed},
		{"site.postgen.ink_mix", &texts.PostgenInkMix},
		{"site.postgen.source_heading", &texts.PostgenSourceHeading},
		{"site.postgen.link_label", &texts.PostgenLinkLabel},
		{"site.postgen.link_placeholder", &texts.PostgenLinkPlaceholder},
		{"site.postgen.link_open", &texts.PostgenLinkOpen},
		{"site.postgen.link_invalid", &texts.PostgenLinkInvalid},
		{"site.postgen.link_not_found", &texts.PostgenLinkNotFound},
		{"site.postgen.link_license", &texts.PostgenLinkLicense},
		{"site.postgen.file_label", &texts.PostgenFileLabel},
		{"site.postgen.file_hint", &texts.PostgenFileHint},
		{"site.postgen.credit_local", &texts.PostgenCreditLocal},
		{"site.postgen.network_error", &texts.PostgenNetworkError},
		{"site.postgen.rotate", &texts.PostgenRotate},
		{"site.postgen.flip", &texts.PostgenFlip},
		{"site.postgen.tone_heading", &texts.PostgenToneHeading},
		{"site.postgen.preset_photo", &texts.PostgenPresetPhoto},
		{"site.postgen.user_presets_label", &texts.PostgenUserPresetsLabel},
		{"site.postgen.preset_apply", &texts.PostgenPresetApply},
		{"site.postgen.preset_delete", &texts.PostgenPresetDelete},
		{"site.postgen.preset_name", &texts.PostgenPresetName},
		{"site.postgen.preset_save", &texts.PostgenPresetSave},
		{"site.postgen.channel_label", &texts.PostgenChannelLabel},
		{"site.postgen.channel_luma", &texts.PostgenChannelLuma},
		{"site.postgen.channel_r", &texts.PostgenChannelR},
		{"site.postgen.channel_g", &texts.PostgenChannelG},
		{"site.postgen.channel_b", &texts.PostgenChannelB},
		{"site.postgen.invert", &texts.PostgenInvert},
		{"site.postgen.histogram_label", &texts.PostgenHistogramLabel},
		{"site.postgen.gamma_label", &texts.PostgenGammaLabel},
		{"site.postgen.auto", &texts.PostgenAuto},
		{"site.postgen.clean_heading", &texts.PostgenCleanHeading},
		{"site.postgen.blur_label", &texts.PostgenBlurLabel},
		{"site.postgen.local_label", &texts.PostgenLocalLabel},
		{"site.postgen.knock_label", &texts.PostgenKnockLabel},
		{"site.postgen.off", &texts.PostgenOff},
		{"site.postgen.raster_heading", &texts.PostgenRasterHeading},
		{"site.postgen.dither_label", &texts.PostgenDitherLabel},
		{"site.postgen.dither_o2x2", &texts.PostgenDitherO2x2},
		{"site.postgen.dither_o4x4", &texts.PostgenDitherO4x4},
		{"site.postgen.dither_o8x8", &texts.PostgenDitherO8x8},
		{"site.postgen.dither_h4x4a", &texts.PostgenDitherH4x4a},
		{"site.postgen.dither_h6x6a", &texts.PostgenDitherH6x6a},
		{"site.postgen.dither_h8x8a", &texts.PostgenDitherH8x8a},
		{"site.postgen.dither_threshold", &texts.PostgenDitherThreshold},
		{"site.postgen.dither_atkinson", &texts.PostgenDitherAtkinson},
		{"site.postgen.dither_fs", &texts.PostgenDitherFs},
		{"site.postgen.grain_label", &texts.PostgenGrainLabel},
		{"site.postgen.speck_label", &texts.PostgenSpeckLabel},
		{"site.postgen.yellow_tone", &texts.PostgenYellowTone},
		{"site.postgen.yellow_warm", &texts.PostgenYellowWarm},
		{"site.postgen.yellow_split_label", &texts.PostgenYellowSplitLabel},
		{"site.postgen.compare", &texts.PostgenCompare},
		{"site.postgen.copy_link", &texts.PostgenCopyLink},
		{"site.postgen.export_heading", &texts.PostgenExportHeading},
		{"site.postgen.format_label", &texts.PostgenFormatLabel},
		{"site.postgen.format_2x3", &texts.PostgenFormat2x3},
		{"site.postgen.format_1x1", &texts.PostgenFormat1x1},
		{"site.postgen.preview_tg_heading", &texts.PostgenPreviewTGHeading},
		{"site.postgen.preview_tg_title_label", &texts.PostgenPreviewTGTitleLabel},
		{"site.postgen.preview_tg_title_placeholder", &texts.PostgenPreviewTGTitlePlaceholder},
		{"site.postgen.drag_hint", &texts.PostgenDragHint},
		{"site.postgen.stage_empty", &texts.PostgenStageEmpty},
		{"site.postgen.stage_label", &texts.PostgenStageLabel},
		{"site.postgen.reset_crop_short", &texts.PostgenResetCropShort},
		{"site.postgen.readout_grain", &texts.PostgenReadoutGrain},
		{"site.postgen.readout_raster", &texts.PostgenReadoutRaster},
		{"site.postgen.readout_ink", &texts.PostgenReadoutInk},
		{"site.postgen.invert_on", &texts.PostgenInvertOn},
		{"site.postgen.invert_off", &texts.PostgenInvertOff},
		{"site.miniapp.games.title", &texts.GamesTitle},
		{"site.miniapp.games.heading", &texts.GamesHeading},
		{"site.miniapp.games.banner", &texts.GamesBanner},
		{"site.miniapp.games.play", &texts.GamesPlay},
		{"site.miniapp.games.knowledge.title", &texts.KnowledgeTitle},
		{"site.miniapp.games.knowledge.heading", &texts.KnowledgeHeading},
		{"site.miniapp.games.loading", &texts.GameLoading},
		{"site.miniapp.games.retry", &texts.GameRetry},
		{"site.miniapp.games.network_error", &texts.GameNetworkError},
		{"site.miniapp.games.expired", &texts.GameExpired},
		{"site.miniapp.games.member_required", &texts.GameMemberRequired},
		{"site.miniapp.games.telegram_required", &texts.GameTelegramRequired},
		{"site.miniapp.games.empty", &texts.GameEmpty},
		{"site.miniapp.games.best", &texts.GameBest},
		{"site.miniapp.games.no_score", &texts.GameNoScore},
		{"site.miniapp.games.level_run_error", &texts.GameLevelRunError},
		{"site.miniapp.games.finish_error", &texts.GameFinishError},
		{"site.miniapp.games.finish_retry", &texts.GameFinishRetry},
		{"site.miniapp.games.score", &texts.GameScoreLabel},
		{"site.miniapp.games.line", &texts.GameLineLabel},
		{"site.miniapp.games.sound_toggle", &texts.GameSoundToggle},
		{"site.miniapp.games.result_heading", &texts.GameResultHeading},
		{"site.miniapp.games.of", &texts.GameOf},
		{"site.miniapp.games.table_heading", &texts.GameTableHeading},
		{"site.miniapp.games.rank", &texts.GameRank},
		{"site.miniapp.games.table_score", &texts.GameTableScore},
		{"site.miniapp.games.play_again", &texts.GamePlayAgain},
		{"site.miniapp.games.back_levels", &texts.GameBackLevels},
		{"site.miniapp.games.level", &texts.GameLevelLabel},
		{"site.miniapp.games.lines_count", &texts.GameLinesCount},
		{"site.miniapp.games.start", &texts.GameStart},
		{"site.miniapp.games.replay", &texts.GameReplay},
		{"site.miniapp.games.miss", &texts.GameMiss},
		{"site.miniapp.games.record", &texts.GameRecord},
		{"site.miniapp.games.next", &texts.GameNext},
		{"site.miniapp.games.name_heading", &texts.GameNameHeading},
		{"site.miniapp.games.name_done", &texts.GameNameDone},
		{"site.miniapp.games.name_error", &texts.GameNameError},
		{"site.miniapp.games.name_erase", &texts.GameNameErase},
		{"site.miniapp.games.name_slot", &texts.GameNameSlot},
	}
	for _, field := range fields {
		value, err := s.text(ctx, field.key, nil)
		if err != nil {
			return appTexts{}, err
		}
		*field.dst = value
	}
	return texts, nil
}

func (s *Server) appPageBase(ctx context.Context, active string) (appPage, error) {
	texts, err := s.loadAppTexts(ctx)
	if err != nil {
		return appPage{}, err
	}
	return appPage{
		appTexts: texts,
		Active:   active,
		AppCSS:   s.appStyles,
		AppJS:    s.appJS,
		ApplyURL: s.applyURL(),
	}, nil
}

func (s *Server) appMeetingLabels(ctx context.Context, date string) (string, string, error) {
	vars := map[string]any{"Date": date}
	loaded, err := s.loadTexts(ctx,
		textSpec{key: "site.miniapp.poster_alt", vars: vars},
		textSpec{key: "site.miniapp.meeting_title", vars: vars},
	)
	if err != nil {
		return "", "", err
	}
	return loaded["site.miniapp.poster_alt"], loaded["site.miniapp.meeting_title"], nil
}

// applyURL ведёт в личный чат бота и запускает существующий сценарий заявки.
func (s *Server) applyURL() string {
	if s.opts.BotUsername == "" {
		return ""
	}
	return "https://t.me/" + s.opts.BotUsername + "?start=apply"
}

func (s *Server) homeData(ctx context.Context, now time.Time, next store.Meeting, visible []store.Meeting) (homePage, error) {
	loaded, err := s.loadTexts(ctx,
		textSpec{key: "site.meta.home.title"},
		textSpec{key: "site.meta.home.description"},
		textSpec{key: "site.home.heading"},
		textSpec{key: "site.footer_text"},
		textSpec{key: "site.topics_heading"},
		textSpec{key: "site.join_link_text"},
		textSpec{key: "site.archive_link_text"},
		textSpec{key: "site.waiting_link_text"},
		textSpec{key: "site.archive_heading"},
		textSpec{key: "site.archive.no_topics"},
	)
	if err != nil {
		return homePage{}, err
	}
	page := homePage{
		Title:           loaded["site.meta.home.title"],
		Description:     loaded["site.meta.home.description"],
		Canonical:       s.canonical("/"),
		CSS:             s.styles,
		PageHeading:     loaded["site.home.heading"],
		FooterText:      loaded["site.footer_text"],
		TopicsHeading:   loaded["site.topics_heading"],
		JoinText:        loaded["site.join_link_text"],
		JoinURL:         s.botURL(),
		BotURL:          s.botURL(),
		ArchiveLinkText: loaded["site.archive_link_text"],
		WaitingText:     loaded["site.waiting_link_text"],
		ArchiveHeading:  loaded["site.archive_heading"],
		NoTopics:        loaded["site.archive.no_topics"],
		// Превью есть всегда: без og:image Telegram показывает старую афишу из своего кэша.
		OGImage: s.canonical(s.logoPreview.URL),
	}
	recent, err := s.pastViews(ctx, now, visible, homeArchivePreview, func(v meetingView) string { return v.URL })
	if err != nil {
		return homePage{}, err
	}
	page.Recent = recent
	if next.ID != 0 {
		view, err := s.meetingView(ctx, next, now)
		if err != nil {
			return homePage{}, err
		}
		page.Next = &view
		poster, err := s.ogImage(ctx, next.ID)
		if err != nil {
			return homePage{}, err
		}
		if poster != "" {
			page.OGImage = poster
		}
		page.JSONLD = s.eventJSONLD(view, now)
		return page, nil
	}
	page.Seasonal, err = s.seasonal(ctx, now)
	if err != nil {
		return homePage{}, err
	}
	if page.Seasonal != nil {
		page.CSS += page.Seasonal.CSS
		page.OGImage = s.canonical(page.Seasonal.Preview)
	}
	return page, nil
}

func (s *Server) archiveData(ctx context.Context, now time.Time, meetings []store.Meeting) (archivePage, error) {
	loaded, err := s.loadTexts(ctx,
		textSpec{key: "site.meta.archive.title"},
		textSpec{key: "site.meta.archive.description"},
		textSpec{key: "site.archive_heading"},
		textSpec{key: "site.archive.empty"},
		textSpec{key: "site.archive.no_topics"},
		textSpec{key: "site.footer_text"},
	)
	if err != nil {
		return archivePage{}, err
	}
	page := archivePage{
		Title:       loaded["site.meta.archive.title"],
		Description: loaded["site.meta.archive.description"],
		Canonical:   s.canonical("/archive"),
		CSS:         s.styles,
		Heading:     loaded["site.archive_heading"],
		Empty:       loaded["site.archive.empty"],
		NoTopics:    loaded["site.archive.no_topics"],
		FooterText:  loaded["site.footer_text"],
	}
	page.Meetings, err = s.pastViews(ctx, now, meetings, 0, func(v meetingView) string { return v.URL })
	if err != nil {
		return archivePage{}, err
	}
	return page, nil
}

// pastViews собирает строки архива из прошедших встреч (список идёт от новых
// к старым): нумерует их с самой ранней и отмечает начало каждого года.
// limit > 0 ограничивает число строк, нумерация при этом остаётся сквозной.
func (s *Server) pastViews(ctx context.Context, now time.Time, meetings []store.Meeting, limit int, link func(meetingView) string) ([]meetingView, error) {
	past := make([]store.Meeting, 0, len(meetings))
	for _, m := range meetings {
		if m.StartsAt < now.Unix() {
			past = append(past, m)
		}
	}
	shown := past
	if limit > 0 && len(shown) > limit {
		shown = shown[:limit]
	}
	views := make([]meetingView, 0, len(shown))
	for i, m := range shown {
		view, err := s.meetingView(ctx, m, now)
		if err != nil {
			return nil, err
		}
		view.Link = link(view)
		view.Number = len(past) - i
		view.YearBreak = i == 0 || view.Year != views[i-1].Year
		views = append(views, view)
	}
	return views, nil
}

// ogImage выбирает картинку для og:image: афишу Telegram, если она не
// заглушка, иначе афишу сайта.
func (s *Server) ogImage(ctx context.Context, meetingID int64) (string, error) {
	telegram, err := s.store.TelegramPosterMeta(ctx, meetingID)
	if err == nil {
		if telegram.Source != "placeholder" {
			return s.canonical(fmt.Sprintf("/media/posters/%d", telegram.ID)), nil
		}
	} else if !store.ErrNoRows(err) {
		return "", err
	}
	site, err := s.store.SitePosterMeta(ctx, meetingID)
	if err == nil {
		return s.canonical(fmt.Sprintf("/media/posters/%d", site.ID)), nil
	}
	if !store.ErrNoRows(err) {
		return "", err
	}
	return "", nil
}

func (s *Server) meetingView(ctx context.Context, m store.Meeting, now time.Time) (meetingView, error) {
	loc := texts.Location()
	start := time.Unix(m.StartsAt, 0).In(loc)
	topics, err := s.store.Topics(ctx, m.ID)
	if err != nil {
		return meetingView{}, err
	}
	names := make([]string, 0, len(topics))
	for _, topic := range topics {
		names = append(names, topic.Text)
	}
	poster, err := s.store.SitePosterMeta(ctx, m.ID)
	if err != nil && !store.ErrNoRows(err) {
		return meetingView{}, err
	}
	var posterData posterView
	if poster.ID != 0 {
		width, height := poster.Width, poster.Height
		if width == 0 || height == 0 {
			width, height = 1080, 1080
		}
		posterData = posterView{
			ID:     poster.ID,
			Width:  width,
			Height: height,
			Cover:  poster.Role == store.PosterRoleSite,
		}
	}
	place := m.Place
	if place == "" {
		place = texts.DefaultPlace
	}
	view := meetingView{
		Slug:            m.Slug,
		Title:           m.Title,
		Description:     m.Description,
		DescriptionHTML: linkify(m.Description),
		Date:            texts.Date(start),
		DateNumeric:     start.Format("02.01.2006"),
		DayMonth:        start.Format("02.01"),
		Year:            start.Format("2006"),
		Weekday:         texts.Weekday(start),
		Time:            texts.Clock(start),
		TimeISO:         start.Format(time.RFC3339),
		Place:           place,
		Topics:          names,
		TopicsShort:     texts.TopicsShort(names),
		Poster:          posterData,
		Cancelled:       m.Status == "cancelled",
		Past:            !start.After(now),
		URL:             s.canonical("/archive/" + m.Slug),
	}
	if view.Cancelled {
		status, err := s.texts.Render(ctx, "site.status.cancelled", nil)
		if err != nil {
			return meetingView{}, err
		}
		view.Status = status.Text
	}
	return view, nil
}
