package site

import (
	"context"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/texts"
)

const (
	// topTopics — сколько тем показывает «Моё».
	topTopics = 3
	// topTopicsWithTies — предел, когда голоса на границе топа равны.
	topTopicsWithTies = 5
)

// miniAppMeetingResults — обезличенные итоги встречи; темы идут по убыванию голосов.
type miniAppMeetingResults struct {
	Rating      string              `json:"rating,omitempty"`
	RatingValue float64             `json:"rating_value,omitempty"`
	Topics      []miniAppTopicCount `json:"topics"`
	// ShownLabel — «3 из 5», когда показаны не все темы.
	ShownLabel string `json:"shown_label,omitempty"`
}

// miniAppAttendedMeeting — встреча, на которой участник был, и состояние её анкеты.
type miniAppAttendedMeeting struct {
	SurveyID int64  `json:"survey_id"`
	Date     string `json:"date"`
	Year     int    `json:"year"`
	Day      string `json:"day"`
	Title    string `json:"title,omitempty"`
	// Label называет встречу для экранных чтецов, когда названия нет.
	Label    string                 `json:"label"`
	Open     bool                   `json:"open"`
	Answered bool                   `json:"answered"`
	Results  *miniAppMeetingResults `json:"results,omitempty"`
}

// formatRating записывает среднюю оценку с десятичной запятой.
func formatRating(value float64) string {
	return strings.Replace(strconv.FormatFloat(value, 'f', 1, 64), ".", ",", 1)
}

// attendedMeeting собирает встречу; итоги появляются только после порога ответов.
func (s *Server) attendedMeeting(ctx context.Context, survey store.AttendedSurvey) (miniAppAttendedMeeting, error) {
	start := time.Unix(survey.StartsAt, 0).In(texts.Location())
	label, err := s.text(ctx, "site.miniapp.meeting_title", map[string]any{"Date": texts.Date(start)})
	if err != nil {
		return miniAppAttendedMeeting{}, err
	}
	out := miniAppAttendedMeeting{
		SurveyID: survey.ID,
		Date:     start.Format("02.01"),
		Year:     start.Year(),
		Day:      texts.Weekday(start),
		Title:    strings.TrimSpace(survey.Title),
		Label:    label,
		Open:     survey.State == "open",
		Answered: survey.Answered,
	}
	summary, err := s.store.SurveySummary(ctx, survey.ID)
	if err != nil {
		return miniAppAttendedMeeting{}, err
	}
	if !summary.Available {
		return out, nil
	}
	results := &miniAppMeetingResults{Topics: make([]miniAppTopicCount, 0, len(summary.Topics))}
	for _, topic := range summary.Topics {
		results.Topics = append(results.Topics, miniAppTopicCount{Text: topic.Text, Count: topic.Count})
	}
	// Равные голоса остаются в порядке программы.
	sort.SliceStable(results.Topics, func(i, j int) bool {
		return results.Topics[i].Count > results.Topics[j].Count
	})
	if summary.RatingAverage > 0 {
		results.Rating = formatRating(summary.RatingAverage)
		results.RatingValue = math.Round(summary.RatingAverage*10) / 10
	}
	out.Results = results
	return out, nil
}

// topByVotes оставляет первые три темы с голосами; при равенстве на границе — до пяти.
func topByVotes(topics []miniAppTopicCount) []miniAppTopicCount {
	n := 0
	for n < len(topics) && n < topTopicsWithTies && topics[n].Count > 0 {
		if n >= topTopics && topics[n].Count != topics[topTopics-1].Count {
			break
		}
		n++
	}
	return topics[:n]
}

// memberMeetings возвращает для «Моё» открытую анкету и последние открывшиеся итоги.
// Если это одна и та же встреча, анкета не дублируется: ответить можно из итогов.
func (s *Server) memberMeetings(ctx context.Context, userID int64) (survey, results *miniAppAttendedMeeting, err error) {
	list, err := s.store.AttendedSurveys(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	for _, item := range list {
		if results != nil && item.State != "open" {
			continue
		}
		meeting, err := s.attendedMeeting(ctx, item)
		if err != nil {
			return nil, nil, err
		}
		switch {
		case results == nil && meeting.Results != nil:
			total := len(meeting.Results.Topics)
			meeting.Results.Topics = topByVotes(meeting.Results.Topics)
			if shown := len(meeting.Results.Topics); shown < total {
				meeting.Results.ShownLabel, err = s.text(ctx, "site.miniapp.me.votes_shown", map[string]any{"Shown": shown, "Total": total})
				if err != nil {
					return nil, nil, err
				}
			}
			results = &meeting
		case meeting.Open && (meeting.Results == nil || !meeting.Answered):
			meeting.Results = nil
			survey = &meeting
		}
	}
	return survey, results, nil
}

// miniAppMeetings отдаёт итоги всех встреч, на которых участник был.
func (s *Server) miniAppMeetings(w http.ResponseWriter, r *http.Request) {
	user, ok := s.miniappSurveyMember(w, r)
	if !ok {
		return
	}
	list, err := s.store.AttendedSurveys(r.Context(), user.ID)
	if err != nil {
		s.failJSON(w, r, "database.request_failed", err)
		return
	}
	meetings := make([]miniAppAttendedMeeting, 0, len(list))
	for _, item := range list {
		meeting, err := s.attendedMeeting(r.Context(), item)
		if err != nil {
			s.failJSON(w, r, errorCode(err), err)
			return
		}
		meetings = append(meetings, meeting)
	}
	writeJSON(w, http.StatusOK, map[string]any{"meetings": meetings})
}

// appMeetings отдаёт оболочку экрана «Все итоги» без личных данных.
func (s *Server) appMeetings(w http.ResponseWriter, r *http.Request) {
	page, err := s.appPageBase(r.Context(), "me")
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	page.Title = page.ResultsTitle
	s.render(r.Context(), w, "app_meetings", page)
}

// logMeetingsFailure пишет сбой: остальные блоки «Моё» от него не зависят.
func (s *Server) logMeetingsFailure(ctx context.Context, err error) {
	logx.Fail(ctx, s.store, errorCode(err), err, "operation", "member_meetings")
}
