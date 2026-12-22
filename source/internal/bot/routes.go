package bot

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/security"
)

var (
	ErrRouteNotFound           = errors.New("notification route not found")
	ErrRouteDisabled           = errors.New("notification route is disabled")
	ErrRouteUnassigned         = errors.New("no game server assigned")
	ErrDestinationDisconnected = errors.New("notification destination is disconnected")
	ErrRouteExists             = errors.New("this game server already has a route for the destination")
)

type Route struct {
	ID                  int64  `json:"id"`
	DestinationID       string `json:"destination_id"`
	ThreadID            int64  `json:"thread_id"`
	ServerID            int64  `json:"server_id"`
	Enabled             bool   `json:"enabled"`
	NotifyServerStarted bool   `json:"notify_server_started"`
	NotifyServerStopped bool   `json:"notify_server_stopped"`
	NotifyPlayerJoined  bool   `json:"notify_player_joined"`
	NotifyPlayerLeft    bool   `json:"notify_player_left"`
}

type RoutePatch struct {
	DestinationEvents
	ServerID *int64 `json:"server_id"`
	Enabled  *bool  `json:"enabled"`
}

const routeColumns = `id, destination_id, thread_id, COALESCE(server_id,0), enabled,
	notify_server_started, notify_server_stopped, notify_player_joined, notify_player_left`

func scanRoute(row interface{ Scan(...any) error }) (Route, error) {
	var route Route
	err := row.Scan(&route.ID, &route.DestinationID, &route.ThreadID, &route.ServerID, &route.Enabled,
		&route.NotifyServerStarted, &route.NotifyServerStopped, &route.NotifyPlayerJoined, &route.NotifyPlayerLeft)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrRouteNotFound
	}
	return route, err
}

func (s *Store) routes(botID int64) ([]Route, error) {
	rows, err := s.DB.Query(`SELECT `+routeColumns+` FROM notification_bot_routes WHERE bot_id=? ORDER BY id`, botID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	routes := make([]Route, 0)
	for rows.Next() {
		route, err := scanRoute(rows)
		if err != nil {
			return nil, err
		}
		routes = append(routes, route)
	}
	return routes, rows.Err()
}

func routeProfile(tx *sql.Tx, id int64) (game.Profile, error) {
	if id <= 0 {
		return game.Profile{}, ErrRouteUnassigned
	}
	var serverType string
	err := tx.QueryRow(`SELECT server_type FROM instances WHERE id=? AND
		(server_directory_id IS NULL OR EXISTS (SELECT 1 FROM server_directories WHERE id=instances.server_directory_id AND linked=1))`, id).Scan(&serverType)
	if errors.Is(err, sql.ErrNoRows) {
		return game.Profile{}, errors.New("the selected game server is unavailable")
	}
	if err != nil {
		return game.Profile{}, err
	}
	return game.Lookup(serverType)
}

func (s *Store) CreateRoute(botID int64, destinationID string, threadID, serverID int64) (Route, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return Route{}, err
	}
	defer tx.Rollback()
	profile, err := routeProfile(tx, serverID)
	if err != nil {
		return Route{}, err
	}
	var connected, approved bool
	err = tx.QueryRow(`SELECT connected, approved FROM notification_bot_destinations
		WHERE bot_id=? AND destination_id=? AND thread_id=?`, botID, destinationID, threadID).Scan(&connected, &approved)
	if errors.Is(err, sql.ErrNoRows) {
		return Route{}, ErrDestinationNotFound
	}
	if err != nil {
		return Route{}, err
	}
	if !connected {
		return Route{}, ErrDestinationDisconnected
	}
	if !approved {
		return Route{}, ErrDestinationPending
	}
	var id int64
	err = tx.QueryRow(`INSERT INTO notification_bot_routes
		(bot_id,destination_id,thread_id,server_id,notify_server_started,notify_server_stopped,notify_player_joined,notify_player_left)
		SELECT id,?,?,?,notify_server_started,notify_server_stopped,notify_player_joined AND ?,notify_player_left AND ?
		FROM notification_bots WHERE id=? ON CONFLICT DO NOTHING RETURNING id`, destinationID, threadID, serverID,
		profile.SupportsNotification(EventPlayerJoined), profile.SupportsNotification(EventPlayerLeft), botID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return Route{}, ErrRouteExists
	}
	if err != nil {
		return Route{}, err
	}
	route, err := scanRoute(tx.QueryRow(`SELECT `+routeColumns+` FROM notification_bot_routes WHERE id=?`, id))
	if err != nil {
		return Route{}, err
	}
	return route, tx.Commit()
}

func (s *Store) PatchRoute(botID, routeID int64, patch RoutePatch) (Route, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return Route{}, err
	}
	defer tx.Rollback()
	route, err := scanRoute(tx.QueryRow(`SELECT `+routeColumns+` FROM notification_bot_routes WHERE bot_id=? AND id=?`, botID, routeID))
	if err != nil {
		return Route{}, err
	}
	if patch.ServerID != nil {
		route.ServerID = *patch.ServerID
		var exists bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM notification_bot_routes
			WHERE bot_id=? AND destination_id=? AND thread_id=? AND server_id=? AND id<>?)`,
			botID, route.DestinationID, route.ThreadID, route.ServerID, routeID).Scan(&exists); err != nil {
			return Route{}, err
		}
		if exists {
			return Route{}, ErrRouteExists
		}
	}
	if patch.ServerID != nil || patch.NotifyServerStarted != nil || patch.NotifyServerStopped != nil ||
		patch.NotifyPlayerJoined != nil || patch.NotifyPlayerLeft != nil {
		profile, err := routeProfile(tx, route.ServerID)
		if err != nil {
			return Route{}, err
		}
		for _, field := range []struct {
			event string
			value *bool
		}{
			{EventServerStarted, patch.NotifyServerStarted}, {EventServerStopped, patch.NotifyServerStopped},
			{EventPlayerJoined, patch.NotifyPlayerJoined}, {EventPlayerLeft, patch.NotifyPlayerLeft},
		} {
			if field.value != nil && *field.value && !profile.SupportsNotification(field.event) {
				return Route{}, fmt.Errorf("%s does not support this notification", profile.Name)
			}
		}
	}
	_, err = tx.Exec(`UPDATE notification_bot_routes SET server_id=NULLIF(?,0), enabled=COALESCE(?,enabled),
		notify_server_started=COALESCE(?,notify_server_started), notify_server_stopped=COALESCE(?,notify_server_stopped),
		notify_player_joined=COALESCE(?,notify_player_joined), notify_player_left=COALESCE(?,notify_player_left), legacy=0
		WHERE id=?`, route.ServerID, patch.Enabled, patch.NotifyServerStarted, patch.NotifyServerStopped,
		patch.NotifyPlayerJoined, patch.NotifyPlayerLeft, routeID)
	if err != nil {
		return Route{}, err
	}
	route, err = scanRoute(tx.QueryRow(`SELECT `+routeColumns+` FROM notification_bot_routes WHERE id=?`, routeID))
	if err != nil {
		return Route{}, err
	}
	return route, tx.Commit()
}

func (s *Store) DeleteRoute(botID, routeID int64) error {
	result, err := s.DB.Exec(`DELETE FROM notification_bot_routes WHERE id=? AND bot_id=?`, routeID, botID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrRouteNotFound
	}
	return err
}

func (s *Store) routeTestTarget(botID, routeID int64) (Target, string, error) {
	var target Target
	var token []byte
	var botEnabled, routeEnabled, connected, approved bool
	var serverID int64
	var serverName string
	err := s.DB.QueryRow(`SELECT b.id,b.name,b.provider,b.token_enc,b.dns_server,d.destination_id,d.thread_id,d.connection_version,
		b.enabled,r.enabled,d.connected,d.approved,COALESCE(r.server_id,0),COALESCE(NULLIF(i.display_name,''),i.slug,'')
		FROM notification_bot_routes r JOIN notification_bots b ON b.id=r.bot_id
		JOIN notification_bot_destinations d USING (bot_id,destination_id,thread_id)
		LEFT JOIN instances i ON i.id=r.server_id AND
			(i.server_directory_id IS NULL OR EXISTS (SELECT 1 FROM server_directories WHERE id=i.server_directory_id AND linked=1))
		WHERE r.id=? AND r.bot_id=?`, routeID, botID).Scan(&target.ID, &target.Name, &target.Provider, &token,
		&target.DNSServer, &target.DestinationID, &target.ThreadID, &target.ConnectionVersion,
		&botEnabled, &routeEnabled, &connected, &approved, &serverID, &serverName)
	if errors.Is(err, sql.ErrNoRows) {
		return Target{}, "", ErrRouteNotFound
	}
	if err != nil {
		return Target{}, "", err
	}
	switch {
	case !botEnabled:
		return Target{}, "", ErrDisabled
	case !routeEnabled:
		return Target{}, "", ErrRouteDisabled
	case !connected:
		return Target{}, "", ErrDestinationDisconnected
	case !approved:
		return Target{}, "", ErrDestinationPending
	case serverID == 0 || serverName == "":
		return Target{}, "", ErrRouteUnassigned
	}
	secret, err := security.Decrypt(s.SecretKey, token)
	target.Token = string(secret)
	return target, serverName, err
}

// Legacy API clients can supply a single source when creating a bot with
// destinations. Its routes stop following those defaults once edited directly.
func seedLegacyRoutes(tx *sql.Tx, botID int64) error {
	_, err := tx.Exec(`INSERT INTO notification_bot_routes
		(bot_id,destination_id,thread_id,server_id,notify_server_started,notify_server_stopped,notify_player_joined,notify_player_left,legacy)
		SELECT b.id,d.destination_id,d.thread_id,b.server_id,
			COALESCE(d.notify_server_started,b.notify_server_started), COALESCE(d.notify_server_stopped,b.notify_server_stopped),
			COALESCE(d.notify_player_joined,b.notify_player_joined), COALESCE(d.notify_player_left,b.notify_player_left), 1
		FROM notification_bots b JOIN notification_bot_destinations d ON d.bot_id=b.id
		WHERE b.id=? AND d.approved=1 AND b.server_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM notification_bot_routes r
			WHERE r.bot_id=d.bot_id AND r.destination_id=d.destination_id AND r.thread_id=d.thread_id
			AND (r.server_id=b.server_id OR r.legacy=1))`, botID)
	return err
}

func updateLegacyRoutes(tx *sql.Tx, botID int64, patch Patch) error {
	if patch.ServerID != nil {
		if _, err := tx.Exec(`UPDATE notification_bot_routes SET server_id=NULLIF(?,0) WHERE bot_id=? AND legacy=1`, *patch.ServerID, botID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE notification_bot_routes AS r SET
		notify_server_started=COALESCE((SELECT COALESCE(d.notify_server_started,?) FROM notification_bot_destinations d WHERE d.bot_id=r.bot_id AND d.destination_id=r.destination_id AND d.thread_id=r.thread_id), r.notify_server_started),
		notify_server_stopped=COALESCE((SELECT COALESCE(d.notify_server_stopped,?) FROM notification_bot_destinations d WHERE d.bot_id=r.bot_id AND d.destination_id=r.destination_id AND d.thread_id=r.thread_id), r.notify_server_stopped),
		notify_player_joined=COALESCE((SELECT COALESCE(d.notify_player_joined,?) FROM notification_bot_destinations d WHERE d.bot_id=r.bot_id AND d.destination_id=r.destination_id AND d.thread_id=r.thread_id), r.notify_player_joined),
		notify_player_left=COALESCE((SELECT COALESCE(d.notify_player_left,?) FROM notification_bot_destinations d WHERE d.bot_id=r.bot_id AND d.destination_id=r.destination_id AND d.thread_id=r.thread_id), r.notify_player_left)
		WHERE bot_id=? AND legacy=1`, patch.NotifyServerStarted, patch.NotifyServerStopped, patch.NotifyPlayerJoined, patch.NotifyPlayerLeft, botID); err != nil {
		return err
	}
	if patch.ServerID != nil || patch.Destinations != nil || patch.DestinationID != nil {
		return seedLegacyRoutes(tx, botID)
	}
	return nil
}

func (s *Store) renameDestination(botID int64, destinationID string, threadID int64, name, threadName string) error {
	_, err := s.DB.Exec(`UPDATE notification_bot_destinations SET
		display_name=COALESCE(NULLIF(?,''),display_name), thread_name=COALESCE(NULLIF(?,''),thread_name)
		WHERE bot_id=? AND destination_id=? AND thread_id=?`, name, threadName, botID, destinationID, threadID)
	return err
}

type RouteServer struct {
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	ServerType   string   `json:"server_type"`
	IconRevision int64    `json:"icon_revision"`
	CreatedAt    string   `json:"created_at"`
	Events       []string `json:"events"`
}

func (s *Store) RouteServers() ([]RouteServer, error) {
	rows, err := s.DB.Query(`SELECT id,COALESCE(NULLIF(display_name,''),slug),server_type,icon_revision,created_at FROM instances
		WHERE server_directory_id IS NULL OR EXISTS (SELECT 1 FROM server_directories WHERE id=instances.server_directory_id AND linked=1)
		ORDER BY display_name COLLATE NOCASE,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	servers := make([]RouteServer, 0)
	for rows.Next() {
		var server RouteServer
		if err := rows.Scan(&server.ID, &server.Name, &server.ServerType, &server.IconRevision, &server.CreatedAt); err != nil {
			return nil, err
		}
		if profile, err := game.Lookup(server.ServerType); err == nil {
			server.Events = profile.NotificationEvents()
			servers = append(servers, server)
		}
	}
	return servers, rows.Err()
}

var ErrDestinationPending = errors.New("approve this notification destination in Bonghos before routing events")

func (s *Store) ApproveDestination(botID int64, destination string, threadID int64) error {
	result, err := s.DB.Exec(`UPDATE notification_bot_destinations SET approved=1
   WHERE bot_id=? AND destination_id=? AND thread_id=? AND connected=1`, botID, destination, threadID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return ErrDestinationNotFound
	}
	return err
}
