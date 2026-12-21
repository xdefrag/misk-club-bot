package bot

import (
	"context"
	"fmt"
	"strings"

	"github.com/go-telegram/bot/models"

	"misk-club-bot/internal/telegram"
)

// Префиксы callback-данных. Формат задаётся здесь и используется как при
// разборе, так и при построении кнопок.
const (
	cbMeetingBack            = "mtg:back"
	cbMeetingCancelInput     = "mtg:cancelinput"
	cbMeetingSkipDescription = "mtg:skipdescription"
	cbMeetingOpen            = "mtg:open:"
	cbMeetingDatetime        = "mtg:dt:"
	cbMeetingTitle           = "mtg:title:"
	cbMeetingDescription     = "mtg:description:"
	cbMeetingTopic           = "mtg:topic:"
	cbMeetingDeleteTopics    = "mtg:deltopics:"
	cbMeetingDeleteTopic     = "mtg:dtopic:"
	cbMeetingPlace           = "mtg:place:"
	cbMeetingPoster          = "mtg:poster:"
	cbMeetingTGPoster        = "mtg:tgposter:"
	cbMeetingRebuildPoster   = "mtg:rebuildposter:"
	cbMeetingSync            = "mtg:sync:"
	cbMeetingCancel          = "mtg:cancel:"
	cbMeetingCancelYes       = "mtg:cancelyes:"
	cbMeetingCancelNo        = "mtg:cancelno:"
	cbMeetingDelete          = "mtg:delete:"
	cbMeetingDeleteYes       = "mtg:deleteyes:"
	cbMeetingDeleteNo        = "mtg:deleteno:"
	cbMeetingPublish         = "mtg:publish:"

	cbRSVPList      = "rsvp:list:"
	cbRSVPRemove    = "rsvp:rm:"
	cbRSVPRemoveYes = "rsvp:rmyes:"
	cbRSVPBack      = "rsvp:back:"

	cbSurveyPrefix  = "srv:"
	cbSurveyList    = "srv:list"
	cbSurveyMenu    = "srv:menu"
	cbSurveyLaunch  = "srv:launch:"
	cbSurveyOpen    = "srv:open:"
	cbSurveyResults = "srv:resp:"
	cbSurveyAnswer  = "srv:ans:"

	cbAppPrefix  = "app:"
	cbAppMenu    = "app:menu"
	cbAppList    = "app:list:"
	cbAppOpen    = "app:open:"
	cbAppApprove = "app:approve:"
	cbAppReject  = "app:reject:"
)

// callbackRoute связывает префикс callback-данных с обработчиком.
// arity: 0 — точное совпадение, 1 — callbackID, 2 — callbackPair.
type callbackRoute struct {
	prefix string
	arity  int
	handle func(ctx context.Context, user models.User, args []int64) error
}

func (r callbackRoute) matches(data string) bool {
	if r.arity == 0 {
		return data == r.prefix
	}
	return strings.HasPrefix(data, r.prefix)
}

func (r callbackRoute) parse(data string) ([]int64, bool) {
	switch r.arity {
	case 0:
		return nil, true
	case 1:
		id, ok := callbackID(data, r.prefix)
		if !ok {
			return nil, false
		}
		return []int64{id}, true
	case 2:
		first, second, ok := callbackPair(data, r.prefix)
		if !ok {
			return nil, false
		}
		return []int64{first, second}, true
	default:
		return nil, false
	}
}

func (s *Service) callbackRoutes() []callbackRoute {
	return []callbackRoute{
		{prefix: cbMeetingBack, arity: 0, handle: func(ctx context.Context, user models.User, _ []int64) error {
			if err := s.resetDialog(ctx, user.ID); err != nil {
				return err
			}
			s.mainMenu(ctx, user.ID, actorFromUser(user))
			return nil
		}},
		{prefix: cbMeetingCancelInput, arity: 0, handle: func(ctx context.Context, user models.User, _ []int64) error {
			state, err := s.store.Dialog(ctx, user.ID)
			if err != nil {
				return fmt.Errorf("load dialog: %w", err)
			}
			if err := s.resetDialog(ctx, user.ID); err != nil {
				return err
			}
			s.sendKey(ctx, user.ID, "bot.common.cancelled", nil, telegram.Markup{})
			switch {
			case state.Flow == "meeting" && state.MeetingID != 0:
				s.meetingMenu(ctx, user.ID, state.MeetingID)
			case state.Flow == "application_review" && state.ApplicationID != 0:
				s.openApplication(ctx, user.ID, state.ApplicationID)
			default:
				s.mainMenu(ctx, user.ID, actorFromUser(user))
			}
			return nil
		}},
		{prefix: cbMeetingSkipDescription, arity: 0, handle: func(ctx context.Context, user models.User, _ []int64) error {
			return s.skipDescription(ctx, user)
		}},
		{prefix: cbMeetingOpen, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.openMeeting(ctx, user.ID, args[0])
		}},
		{prefix: cbMeetingDatetime, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.startStep(ctx, user.ID, args[0], "datetime")
		}},
		{prefix: cbMeetingTitle, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.startStep(ctx, user.ID, args[0], "title")
		}},
		{prefix: cbMeetingDescription, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.startStep(ctx, user.ID, args[0], "description")
		}},
		{prefix: cbMeetingTopic, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.startStep(ctx, user.ID, args[0], "topic")
		}},
		{prefix: cbMeetingDeleteTopics, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			s.topicsList(ctx, user.ID, args[0])
			return nil
		}},
		{prefix: cbMeetingDeleteTopic, arity: 2, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.deleteTopic(ctx, user, args[0], args[1])
		}},
		{prefix: cbMeetingPlace, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.startStep(ctx, user.ID, args[0], "place")
		}},
		{prefix: cbMeetingPoster, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.startStep(ctx, user.ID, args[0], "illustration")
		}},
		{prefix: cbMeetingTGPoster, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.startStep(ctx, user.ID, args[0], "tg_poster")
		}},
		{prefix: cbMeetingRebuildPoster, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.rebuildTelegramPoster(ctx, user, args[0])
		}},
		{prefix: cbMeetingSync, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.syncAction(ctx, user, args[0])
		}},
		{prefix: cbMeetingCancel, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.confirmCancel(ctx, user.ID, args[0])
		}},
		{prefix: cbMeetingCancelYes, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.cancelMeeting(ctx, user, args[0])
		}},
		{prefix: cbMeetingCancelNo, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.openMeeting(ctx, user.ID, args[0])
		}},
		{prefix: cbMeetingDelete, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.confirmDelete(ctx, user.ID, args[0])
		}},
		{prefix: cbMeetingDeleteYes, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.deleteAnnouncement(ctx, user, args[0])
		}},
		{prefix: cbMeetingDeleteNo, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.openMeeting(ctx, user.ID, args[0])
		}},
		{prefix: cbMeetingPublish, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.publishAnnouncement(ctx, user, args[0])
		}},
		{prefix: cbRSVPList, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.sendRSVPList(ctx, user.ID, args[0])
		}},
		{prefix: cbRSVPRemove, arity: 2, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.confirmRemoveRSVPMark(ctx, user.ID, args[0], args[1])
		}},
		{prefix: cbRSVPRemoveYes, arity: 2, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.removeRSVPMark(ctx, user, args[0], args[1])
		}},
		{prefix: cbRSVPBack, arity: 1, handle: func(ctx context.Context, user models.User, args []int64) error {
			return s.openMeeting(ctx, user.ID, args[0])
		}},
	}
}
