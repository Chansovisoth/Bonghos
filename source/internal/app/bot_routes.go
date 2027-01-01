package app

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/bot"
)

func (a *App) handleBotRoute(w http.ResponseWriter, r *http.Request) {
	id, err := botID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var routeID int64
	if r.Method != http.MethodPost || r.PathValue("route") != "" {
		routeID, err = strconv.ParseInt(r.PathValue("route"), 10, 64)
		if err != nil || routeID <= 0 {
			writeErr(w, http.StatusBadRequest, errors.New("invalid notification route"))
			return
		}
	}

	var route bot.Route
	status, action := http.StatusOK, ""
	switch {
	case r.Method == http.MethodPost && routeID == 0:
		var request struct {
			DestinationID string `json:"destination_id"`
			ThreadID      int64  `json:"thread_id"`
			ServerID      int64  `json:"server_id"`
		}
		if err := readJSON(r, &request, 4096); err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("invalid request"))
			return
		}
		route, err = a.Bots.CreateRoute(id, request.DestinationID, request.ThreadID, request.ServerID)
		routeID, status, action = route.ID, http.StatusCreated, "notification_route_created"
	case r.Method == http.MethodPatch:
		var patch bot.RoutePatch
		if err := readJSON(r, &patch, 4096); err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("invalid request"))
			return
		}
		route, err = a.Bots.PatchRoute(id, routeID, patch)
		action = "notification_route_updated"
	case r.Method == http.MethodDelete:
		err = a.Bots.DeleteRoute(id, routeID)
		action = "notification_route_removed"
	case r.Method == http.MethodPost:
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		err = a.BotNotify.TestRoute(ctx, id, routeID)
		action = "notification_route_tested"
	default:
		methodNotAllowed(w)
		return
	}
	if err != nil {
		switch {
		case errors.Is(err, bot.ErrNotFound), errors.Is(err, bot.ErrRouteNotFound), errors.Is(err, bot.ErrDestinationNotFound):
			status = http.StatusNotFound
		case errors.Is(err, bot.ErrRouteExists), errors.Is(err, bot.ErrDestinationDisconnected),
			errors.Is(err, bot.ErrDisabled), errors.Is(err, bot.ErrRouteDisabled), errors.Is(err, bot.ErrRouteUnassigned):
			status = http.StatusConflict
		default:
			status = http.StatusBadRequest
			if action == "notification_route_tested" {
				status = http.StatusBadGateway
			}
		}
		writeErr(w, status, err)
		return
	}
	user := currentUser(r)
	a.audit(user.ID, user.Username, action, strconv.FormatInt(id, 10), strconv.FormatInt(routeID, 10), remoteIP(r))
	if route.ID > 0 {
		writeJSON(w, status, route)
	} else {
		writeJSON(w, status, map[string]bool{"ok": true})
	}
}
