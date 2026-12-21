package store

import "database/sql"

// ClubUser — пользователь, замеченный ботом.
type ClubUser struct {
	TGID      int64  `db:"tg_id"`
	Username  string `db:"username"`
	FirstName string `db:"first_name"`
	LastName  string `db:"last_name"`
	SeenAt    int64  `db:"seen_at"`
}

// MembershipObservation — наблюдение членства в чате или канале.
type MembershipObservation struct {
	ID         int64  `db:"id"`
	UserID     int64  `db:"user_id"`
	Resource   string `db:"resource"`
	State      string `db:"state"`
	Source     string `db:"source"`
	ObservedAt int64  `db:"observed_at"`
}

// Meeting — встреча клуба.
type Meeting struct {
	ID             int64         `db:"id"`
	Slug           string        `db:"slug"`
	StartsAt       int64         `db:"starts_at"`
	LocalDate      string        `db:"local_date"`
	LocalTime      string        `db:"local_time"`
	TZ             string        `db:"tz"`
	Place          string        `db:"place"`
	Title          string        `db:"title"`
	Description    string        `db:"description"`
	Status         string        `db:"status"`
	Source         string        `db:"source"`
	CreatedAt      int64         `db:"created_at"`
	UpdatedAt      int64         `db:"updated_at"`
	OriginUpdateID sql.NullInt64 `db:"origin_update_id"`
}

// MeetingTopic — тема встречи.
type MeetingTopic struct {
	ID        int64         `db:"id"`
	MeetingID int64         `db:"meeting_id"`
	Position  int64         `db:"position"`
	Text      string        `db:"text"`
	DeletedAt sql.NullInt64 `db:"deleted_at"`
}

// Роли афиш встречи.
const (
	PosterRoleBoth     = "both"
	PosterRoleSite     = "site"
	PosterRoleTelegram = "telegram"
)

// PosterAsset — афиша встречи.
type PosterAsset struct {
	ID        int64  `db:"id"`
	MeetingID int64  `db:"meeting_id"`
	Role      string `db:"role"`
	Source    string `db:"source"`
	MimeType  string `db:"mime_type"`
	Data      []byte `db:"data"`
	Width     int64  `db:"width"`
	Height    int64  `db:"height"`
	RenderKey string `db:"render_key"`
	TGFileID  string `db:"tg_file_id"`
	IsCurrent int64  `db:"is_current"`
	CreatedAt int64  `db:"created_at"`
}

// ChannelPublication — сообщение анонса в канале.
type ChannelPublication struct {
	ID                int64         `db:"id"`
	MeetingID         int64         `db:"meeting_id"`
	TGChatID          int64         `db:"tg_chat_id"`
	TGMessageID       int64         `db:"tg_message_id"`
	State             string        `db:"state"`
	TemplateKey       string        `db:"template_key"`
	TemplateVersionID int64         `db:"template_version_id"`
	Caption           string        `db:"caption"`
	PosterID          int64         `db:"poster_id"`
	PublishedAt       int64         `db:"published_at"`
	UpdatedAt         int64         `db:"updated_at"`
	DeletedAt         sql.NullInt64 `db:"deleted_at"`
}

// Template — описание шаблона.
type Template struct {
	Key         string `db:"key"`
	AllowedVars string `db:"allowed_vars"`
	Description string `db:"description"`
}

// TemplateVersion — версия текста шаблона.
type TemplateVersion struct {
	ID          int64  `db:"id"`
	TemplateKey string `db:"template_key"`
	Version     int64  `db:"version"`
	Text        string `db:"text"`
	Author      string `db:"author"`
	CreatedAt   int64  `db:"created_at"`
	IsActive    int64  `db:"is_active"`
}

// Setting — текущее значение настройки.
type Setting struct {
	Key       string `db:"key"`
	Value     string `db:"value"`
	UpdatedAt int64  `db:"updated_at"`
}

// AuditEntry — запись журнала действий.
type AuditEntry struct {
	ID         int64  `db:"id"`
	At         int64  `db:"at"`
	Action     string `db:"action"`
	EntityType string `db:"entity_type"`
	EntityID   int64  `db:"entity_id"`
	ActorType  string `db:"actor_type"`
	ActorTGID  int64  `db:"actor_tg_id"`
	ActorName  string `db:"actor_name"`
	Details    string `db:"details"`
}

// ErrorEntry — запись журнала ошибок.
type ErrorEntry struct {
	ID        int64  `db:"id"`
	At        int64  `db:"at"`
	Operation string `db:"operation"`
	Message   string `db:"message"`
	Context   string `db:"context"`
}

// InboundUpdate — входящее обновление Telegram.
type InboundUpdate struct {
	UpdateID   int64         `db:"update_id"`
	ReceivedAt int64         `db:"received_at"`
	Type       string        `db:"type"`
	Payload    []byte        `db:"payload"`
	Status     string        `db:"status"`
	Attempts   int64         `db:"attempts"`
	ErrorID    sql.NullInt64 `db:"error_id"`
}

// DialogState — состояние диалога пользователя.
type DialogState struct {
	UserTGID      int64  `db:"user_tg_id"`
	Flow          string `db:"flow"`
	Step          string `db:"step"`
	MeetingID     int64  `db:"meeting_id"`
	ApplicationID int64  `db:"application_id"`
	UpdatedAt     int64  `db:"updated_at"`
}

// Application — заявка на вступление в клуб.
type Application struct {
	ID                    int64         `db:"id"`
	UserTGID              int64         `db:"user_tg_id"`
	Message               string        `db:"message"`
	ApplicantName         string        `db:"applicant_name"`
	ApplicantUsername     string        `db:"applicant_username"`
	Status                string        `db:"status"`
	SubmittedAt           int64         `db:"submitted_at"`
	UpdatedAt             int64         `db:"updated_at"`
	PreviousApplicationID sql.NullInt64 `db:"previous_application_id"`
	RepeatAfter           sql.NullInt64 `db:"repeat_after"`
}

// RSVPRound — цикл сбора отметок участия на конкретное расписание встречи.
type RSVPRound struct {
	ID         int64  `db:"id"`
	MeetingID  int64  `db:"meeting_id"`
	StartsAt   int64  `db:"starts_at"`
	LocalDate  string `db:"local_date"`
	LocalTime  string `db:"local_time"`
	TZ         string `db:"tz"`
	Place      string `db:"place"`
	PublishAt  int64  `db:"publish_at"`
	DeadlineAt int64  `db:"deadline_at"`
	State      string `db:"state"`
	EndReason  string `db:"end_reason"`
	PollID     string `db:"poll_id"`
	ChatID     int64  `db:"chat_id"`
	MessageID  int64  `db:"message_id"`
	CreatedAt  int64  `db:"created_at"`
	UpdatedAt  int64  `db:"updated_at"`
}

// ScheduledAction — отложенное фоновое действие.
type ScheduledAction struct {
	ID        int64         `db:"id"`
	MeetingID int64         `db:"meeting_id"`
	RoundID   sql.NullInt64 `db:"round_id"`
	Kind      string        `db:"kind"`
	RunAt     int64         `db:"run_at"`
	State     string        `db:"state"`
	Attempts  int64         `db:"attempts"`
	ErrorID   sql.NullInt64 `db:"error_id"`
	CreatedAt int64         `db:"created_at"`
	UpdatedAt int64         `db:"updated_at"`
}

// AttendanceMark — текущее эффективное состояние отметки участника в раунде.
type AttendanceMark struct {
	ID        int64  `db:"id"`
	RoundID   int64  `db:"round_id"`
	UserTGID  int64  `db:"user_tg_id"`
	State     string `db:"state"`
	Source    string `db:"source"`
	UpdatedAt int64  `db:"updated_at"`
}

// AttendanceMarkView — отметка вместе с профилем участника для админского списка.
type AttendanceMarkView struct {
	RoundID   int64  `db:"round_id"`
	UserTGID  int64  `db:"user_tg_id"`
	State     string `db:"state"`
	FirstName string `db:"first_name"`
	LastName  string `db:"last_name"`
	Username  string `db:"username"`
}

// AttendanceHistory — неизменяемая запись изменения отметки.
type AttendanceHistory struct {
	ID            int64         `db:"id"`
	RoundID       int64         `db:"round_id"`
	UserTGID      int64         `db:"user_tg_id"`
	PreviousState string        `db:"previous_state"`
	NewState      string        `db:"new_state"`
	Action        string        `db:"action"`
	ActorType     string        `db:"actor_type"`
	ActorTGID     int64         `db:"actor_tg_id"`
	ActorName     string        `db:"actor_name"`
	UpdateID      sql.NullInt64 `db:"update_id"`
	At            int64         `db:"at"`
}

// FeedbackSurvey — опрос после встречи.
type FeedbackSurvey struct {
	ID          int64         `db:"id"`
	MeetingID   int64         `db:"meeting_id"`
	State       string        `db:"state"`
	CreatedBy   int64         `db:"created_by"`
	CreatedAt   int64         `db:"created_at"`
	OpenedAt    int64         `db:"opened_at"`
	ClosedAt    sql.NullInt64 `db:"closed_at"`
	CloseReason string        `db:"close_reason"`
	TGChatID    int64         `db:"tg_chat_id"`
	TGMessageID int64         `db:"tg_message_id"`
}

// SurveyQuestion — снимок вопроса анкеты.
type SurveyQuestion struct {
	ID        int64         `db:"id"`
	SurveyID  int64         `db:"survey_id"`
	Position  int64         `db:"position"`
	Type      string        `db:"type"`
	Text      string        `db:"text"`
	MinRating sql.NullInt64 `db:"min_rating"`
	MaxRating sql.NullInt64 `db:"max_rating"`
	Required  int64         `db:"required"`
}

// SurveyOption — снимок варианта темы.
type SurveyOption struct {
	ID         int64         `db:"id"`
	QuestionID int64         `db:"question_id"`
	Position   int64         `db:"position"`
	TopicID    sql.NullInt64 `db:"topic_id"`
	Text       string        `db:"text"`
}

// SurveyResponse — одна неизменяемая отправка анкеты.
type SurveyResponse struct {
	ID          int64         `db:"id"`
	SurveyID    int64         `db:"survey_id"`
	UserTGID    int64         `db:"user_tg_id"`
	Rating      sql.NullInt64 `db:"rating"`
	Comment     string        `db:"comment"`
	SubmittedAt int64         `db:"submitted_at"`
}

// SurveyResponseView — ответ вместе с профилем участника.
type SurveyResponseView struct {
	ID          int64         `db:"id"`
	SurveyID    int64         `db:"survey_id"`
	UserTGID    int64         `db:"user_tg_id"`
	Rating      sql.NullInt64 `db:"rating"`
	Comment     string        `db:"comment"`
	SubmittedAt int64         `db:"submitted_at"`
	FirstName   string        `db:"first_name"`
	LastName    string        `db:"last_name"`
	Username    string        `db:"username"`
}

// ApplicationDecision — неизменяемое решение администратора по заявке.
type ApplicationDecision struct {
	ID            int64          `db:"id"`
	ApplicationID int64          `db:"application_id"`
	Decision      string         `db:"decision"`
	AdminTGID     int64          `db:"admin_tg_id"`
	AdminName     string         `db:"admin_name"`
	DecidedAt     int64          `db:"decided_at"`
	Reason        sql.NullString `db:"reason"`
}

var (
	meetingColumns = []string{
		"id", "slug", "starts_at", "local_date", "local_time", "tz",
		"place", "title", "description", "status", "source", "created_at", "updated_at", "origin_update_id",
	}
	meetingColumnsPrefixed = []string{
		"m.id", "m.slug", "m.starts_at", "m.local_date", "m.local_time", "m.tz",
		"m.place", "m.title", "m.description", "m.status", "m.source", "m.created_at", "m.updated_at", "m.origin_update_id",
	}
	topicColumns  = []string{"id", "meeting_id", "position", "text", "deleted_at"}
	posterColumns = []string{
		"id", "meeting_id", "role", "source", "mime_type", "data", "width", "height",
		"render_key", "tg_file_id", "is_current", "created_at",
	}
	// posterMetaColumns читает картинку только у старых строк без размеров,
	// чтобы вычислить их; остальным BLOB не нужен.
	posterMetaColumns = []string{
		"id", "meeting_id", "role", "source", "mime_type",
		"CASE WHEN width = 0 OR height = 0 THEN data ELSE X'' END AS data",
		"width", "height", "render_key", "tg_file_id", "is_current", "created_at",
	}
	posterColumnsPrefixed = []string{
		"p.id", "p.meeting_id", "p.role", "p.source", "p.mime_type", "p.data", "p.width",
		"p.height", "p.render_key", "p.tg_file_id", "p.is_current", "p.created_at",
	}
	publicationColumns = []string{"id", "meeting_id", "tg_chat_id", "tg_message_id", "state", "template_key", "template_version_id", "caption", "poster_id", "published_at", "updated_at", "deleted_at"}
	templateColumns    = []string{"id", "template_key", "version", "text", "author", "created_at", "is_active"}
	auditColumns       = []string{"id", "at", "action", "entity_type", "entity_id", "actor_type", "actor_tg_id", "actor_name", "details"}
	updateColumns      = []string{"update_id", "received_at", "type", "payload", "status", "attempts", "error_id"}
	dialogColumns      = []string{"user_tg_id", "flow", "step", "meeting_id", "application_id", "updated_at"}
	applicationColumns = []string{
		"id", "user_tg_id", "message", "applicant_name", "applicant_username",
		"status", "submitted_at", "updated_at", "previous_application_id", "repeat_after",
	}
	rsvpRoundColumns = []string{
		"id", "meeting_id", "starts_at", "local_date", "local_time", "tz", "place",
		"publish_at", "deadline_at", "state", "end_reason", "poll_id", "chat_id",
		"message_id", "created_at", "updated_at",
	}
	scheduledActionColumns = []string{
		"id", "meeting_id", "round_id", "kind", "run_at", "state", "attempts",
		"error_id", "created_at", "updated_at",
	}
	attendanceMarkColumns    = []string{"id", "round_id", "user_tg_id", "state", "source", "updated_at"}
	attendanceHistoryColumns = []string{
		"id", "round_id", "user_tg_id", "previous_state", "new_state", "action",
		"actor_type", "actor_tg_id", "actor_name", "update_id", "at",
	}
	surveyColumns = []string{
		"id", "meeting_id", "state", "created_by", "created_at", "opened_at",
		"closed_at", "close_reason", "tg_chat_id", "tg_message_id",
	}
	surveyQuestionColumns = []string{
		"id", "survey_id", "position", "type", "text", "min_rating", "max_rating", "required",
	}
	surveyOptionColumns   = []string{"id", "question_id", "position", "topic_id", "text"}
	surveyResponseColumns = []string{
		"id", "survey_id", "user_tg_id", "rating", "comment", "submitted_at",
	}
)
