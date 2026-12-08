package store_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"misk-club-bot/internal/store"
)

func saveApplicant(t *testing.T, st *store.Store, userID int64) {
	t.Helper()
	require.NoError(t, st.SaveUser(context.Background(), store.ClubUser{
		TGID:      userID,
		Username:  "visitor",
		FirstName: "Посетитель",
	}))
}

func submit(t *testing.T, st *store.Store, userID int64, message string, now int64) store.Application {
	t.Helper()
	app, err := st.SubmitApplication(context.Background(), store.Application{
		UserTGID:          userID,
		Message:           message,
		ApplicantName:     "Посетитель",
		ApplicantUsername: "visitor",
	}, now, store.AuditEntry{
		Action:    "application.submitted",
		ActorType: "system",
		ActorTGID: userID,
		ActorName: "Посетитель",
	})
	require.NoError(t, err)
	return app
}

func TestSubmitApplicationEnforcesSingleActive(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	saveApplicant(t, st, 500)

	app := submit(t, st, 500, "Хочу вступить в клуб", 1_000)
	require.NotZero(t, app.ID)
	assert.Equal(t, "pending", app.Status)
	assert.Equal(t, int64(1_000), app.SubmittedAt)
	assert.False(t, app.PreviousApplicationID.Valid)

	active, err := st.ActiveApplication(ctx, 500)
	require.NoError(t, err)
	assert.Equal(t, app.ID, active.ID)

	_, err = st.SubmitApplication(ctx, store.Application{UserTGID: 500, Message: "Ещё одна"}, 1_001, store.AuditEntry{Action: "application.submitted"})
	require.ErrorIs(t, err, store.ErrActiveApplication)

	audit, err := st.AuditEntries(ctx, 10)
	require.NoError(t, err)
	require.Len(t, audit, 1)
	assert.Equal(t, "application.submitted", audit[0].Action)
	assert.Equal(t, app.ID, audit[0].EntityID)
}

func TestRejectedApplicationRespectsRepeatDelay(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	saveApplicant(t, st, 501)

	app := submit(t, st, 501, "Первая заявка", 1_000)
	rejected, err := st.DecideApplication(ctx, app.ID, "rejected", "Не сейчас", 2_000, 1_100, store.AuditEntry{
		Action:    "application.rejected",
		ActorTGID: 100,
		ActorName: "Админ",
	})
	require.NoError(t, err)
	assert.Equal(t, "rejected", rejected.Status)
	require.True(t, rejected.RepeatAfter.Valid)
	assert.Equal(t, int64(2_000), rejected.RepeatAfter.Int64)

	_, err = st.SubmitApplication(ctx, store.Application{UserTGID: 501, Message: "Вторая заявка"}, 1_999, store.AuditEntry{Action: "application.submitted"})
	var tooEarly *store.RepeatTooEarlyError
	require.True(t, errors.As(err, &tooEarly))
	assert.Equal(t, int64(2_000), tooEarly.After)

	second := submit(t, st, 501, "Вторая заявка", 2_000)
	require.True(t, second.PreviousApplicationID.Valid)
	assert.Equal(t, app.ID, second.PreviousApplicationID.Int64)

	old, err := st.Application(ctx, app.ID)
	require.NoError(t, err)
	assert.Equal(t, "Первая заявка", old.Message)
	assert.Equal(t, "rejected", old.Status)
}

func TestApprovedApplicationHasNoExpiryAndDecisionIsFinal(t *testing.T) {
	st, path := openStore(t)
	ctx := context.Background()
	saveApplicant(t, st, 502)

	app := submit(t, st, 502, "Прошу принять", 1_000)
	approved, err := st.DecideApplication(ctx, app.ID, "approved", "", 0, 1_100, store.AuditEntry{
		Action:    "application.approved",
		ActorTGID: 100,
		ActorName: "Админ",
	})
	require.NoError(t, err)
	assert.Equal(t, "approved_waiting", approved.Status)
	assert.False(t, approved.RepeatAfter.Valid)

	_, err = st.DecideApplication(ctx, app.ID, "rejected", "поздно", 0, 1_200, store.AuditEntry{Action: "application.rejected"})
	require.ErrorIs(t, err, store.ErrApplicationNotPending)

	db, err := sql.Open("sqlite", "file:"+path+"?_foreign_keys=1")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Exec("UPDATE application_decision SET reason = 'changed'")
	assert.Error(t, err)
	_, err = db.Exec("DELETE FROM application_decision")
	assert.Error(t, err)
	_, err = db.Exec("UPDATE application SET message = 'changed'")
	assert.Error(t, err)
	_, err = db.Exec("UPDATE application SET status = 'invalid' WHERE id = ?", app.ID)
	assert.Error(t, err)
}

func TestCloseActiveApplicationOnMembership(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	saveApplicant(t, st, 503)

	app := submit(t, st, 503, "Активная заявка", 1_000)
	closed, err := st.CloseActiveApplicationMembership(ctx, 503, store.MembershipObservation{
		UserID: 503, Resource: "channel", State: "member", Source: "event",
	}, 1_100, store.AuditEntry{
		Action:    "application.closed_membership",
		ActorType: "system",
		ActorTGID: 503,
		ActorName: "Посетитель",
	})
	require.NoError(t, err)
	assert.True(t, closed)

	found, err := st.Application(ctx, app.ID)
	require.NoError(t, err)
	assert.Equal(t, "closed", found.Status)
	assert.Equal(t, "Активная заявка", found.Message)

	observations, err := st.MembershipObservations(ctx, 10)
	require.NoError(t, err)
	require.Len(t, observations, 1)
	assert.Equal(t, "channel", observations[0].Resource)

	closed, err = st.CloseActiveApplicationMembership(ctx, 503, store.MembershipObservation{
		UserID: 503, Resource: "chat", State: "member", Source: "event",
	}, 1_200, store.AuditEntry{Action: "application.closed_membership", ActorType: "system"})
	require.NoError(t, err)
	assert.False(t, closed)

	audit, err := st.AuditEntries(ctx, 10)
	require.NoError(t, err)
	actions := make([]string, 0, len(audit))
	for _, entry := range audit {
		actions = append(actions, entry.Action)
	}
	assert.Contains(t, actions, "application.closed_membership")
}

func TestDialogKeepsApplicationID(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()

	require.NoError(t, st.SaveDialog(ctx, store.DialogState{
		UserTGID: 100, Flow: "application_review", Step: "reject_reason", ApplicationID: 42,
	}))
	state, err := st.Dialog(ctx, 100)
	require.NoError(t, err)
	assert.Equal(t, int64(42), state.ApplicationID)
	assert.Equal(t, "application_review", state.Flow)
}

func TestNotificationSettingsAreSeeded(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()

	recipients, err := st.NotificationRecipients(ctx)
	require.NoError(t, err)
	assert.Empty(t, recipients)

	delay, err := st.ResubmissionDelay(ctx, 0)
	require.NoError(t, err)
	assert.Equal(t, int64(604800), delay)
}

func TestSaveUserRefreshesProfile(t *testing.T) {
	st, path := openStore(t)
	ctx := context.Background()
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 504, Username: "old", FirstName: "Старое"}))
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 504, Username: "new", FirstName: "Новое"}))

	db, err := sql.Open("sqlite", "file:"+path+"?_foreign_keys=1")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	var count int64
	require.NoError(t, db.QueryRow("SELECT COUNT(*) FROM club_user WHERE tg_id = 504").Scan(&count))
	assert.Equal(t, int64(1), count)
	var username string
	require.NoError(t, db.QueryRow("SELECT username FROM club_user WHERE tg_id = 504").Scan(&username))
	assert.Equal(t, "new", username)
}
