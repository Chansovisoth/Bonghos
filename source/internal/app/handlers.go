package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/auth"
	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/config"
	"github.com/Chansovisoth/Bonghos/internal/files"
	"github.com/Chansovisoth/Bonghos/internal/game"
	"github.com/Chansovisoth/Bonghos/internal/host"
	"github.com/Chansovisoth/Bonghos/internal/instance"
	"github.com/Chansovisoth/Bonghos/internal/minecraft"
	"github.com/Chansovisoth/Bonghos/internal/monitoring"
	"github.com/Chansovisoth/Bonghos/internal/operations"
	"github.com/Chansovisoth/Bonghos/internal/qrcode"
	"github.com/Chansovisoth/Bonghos/internal/runtime/console"
	"github.com/Chansovisoth/Bonghos/internal/runtime/systemd"
	"github.com/Chansovisoth/Bonghos/internal/security"
	"github.com/Chansovisoth/Bonghos/internal/supervisor"
)

// routes builds the complete HTTP handler.
func (a *App) routes() http.Handler {
	mux := http.NewServeMux()

	// --- session / auth -----------------------------------------------------
	mux.HandleFunc("GET /api/auth/turnstile", a.handleTurnstilePublic)
	mux.HandleFunc("GET /api/security/turnstile", a.requirePerm(authorization.PermSecurityManage, a.handleTurnstileSettings))
	mux.HandleFunc("PUT /api/security/turnstile", a.requirePerm(authorization.PermSecurityManage, a.handleTurnstileSettingsUpdate))
	mux.HandleFunc("GET /api/admission", a.requirePerm(authorization.PermHostManage, a.handleAdmissionSettings))
	mux.HandleFunc("PUT /api/admission", a.requirePerm(authorization.PermHostManage, a.handleAdmissionSettingsUpdate))
	mux.HandleFunc("GET /api/limits-settings", a.requirePerm(authorization.PermHostManage, a.handleLimitsSettings))
	mux.HandleFunc("PUT /api/limits-settings", a.requirePerm(authorization.PermHostManage, a.handleLimitsSettingsUpdate))
	mux.HandleFunc("POST /api/auth/login", a.handleLogin)
	mux.HandleFunc("POST /api/auth/passkey/begin", a.handleTurnstilePasskeyLoginBegin)
	mux.HandleFunc("POST /api/auth/passkey/finish", a.handlePasskeyLoginFinish)
	mux.HandleFunc("POST /api/auth/logout", a.requireAuth(a.handleLogout))
	mux.HandleFunc("GET /api/auth/me", a.requireAuth(a.handleMe))
	mux.HandleFunc("GET /api/auth/csrf", a.handleCSRF)
	mux.HandleFunc("GET /api/invitations/{token}", a.handleInvitationCheck)
	mux.HandleFunc("POST /api/invitations/{token}/activate", a.handleInvitationActivate)
	mux.HandleFunc("POST /api/invitations/{token}/totp", a.handleInvitationTOTP)
	mux.HandleFunc("GET /api/passkeys", a.requireAuth(a.handlePasskeyList))
	mux.HandleFunc("POST /api/passkeys/register/begin", a.requireAuth(a.handlePasskeyRegisterBegin))
	mux.HandleFunc("POST /api/passkeys/register/finish", a.requireAuth(a.handlePasskeyRegisterFinish))
	mux.HandleFunc("PATCH /api/passkeys/{id}", a.requireAuth(a.handlePasskeyUpdate))
	mux.HandleFunc("DELETE /api/passkeys/{id}", a.requireAuth(a.handlePasskeyDelete))
	mux.HandleFunc("POST /api/account/reauth/password", a.requireAuth(a.handleAccountPasswordReauth))
	mux.HandleFunc("POST /api/account/reauth/passkey/begin", a.requireAuth(a.handleAccountPasskeyReauthBegin))
	mux.HandleFunc("POST /api/account/reauth/passkey/finish", a.requireAuth(a.handleAccountPasskeyReauthFinish))
	mux.HandleFunc("POST /api/account/password", a.requireAuth(a.handleAccountPasswordChange))
	mux.HandleFunc("POST /api/account/totp/begin", a.requireAuth(a.handleAccountTOTPBegin))
	mux.HandleFunc("POST /api/account/totp/finish", a.requireAuth(a.handleAccountTOTPFinish))
	mux.HandleFunc("GET /api/account/recovery-codes", a.requireAuth(a.handleRecoveryCodeList))
	mux.HandleFunc("POST /api/account/recovery-codes/regenerate", a.requireAuth(a.handleRecoveryCodeRegenerate))

	mux.HandleFunc("GET /api/account/sessions", a.requireAuth(a.handleAccountSessions))
	mux.HandleFunc("DELETE /api/account/sessions", a.requireAuth(a.handleAccountSessions))
	mux.HandleFunc("DELETE /api/account/sessions/{sessionID}", a.requireAuth(a.handleAccountSessions))

	// --- users --------------------------------------------------------------
	mux.HandleFunc("GET /api/users", a.requirePerm(authorization.PermUsersManage, a.handleUserList))
	mux.HandleFunc("GET /api/invitations/pending", a.requirePerm(authorization.PermUsersManage, a.handlePendingInvitations))
	mux.HandleFunc("DELETE /api/invitations/pending/{id}", a.requirePerm(authorization.PermUsersManage, a.handleInvitationRevoke))
	mux.HandleFunc("GET /api/users/{id}/sessions", a.requirePerm(authorization.PermUsersManage, a.handleAccountSessions))
	mux.HandleFunc("DELETE /api/users/{id}/sessions", a.requirePerm(authorization.PermUsersManage, a.handleAccountSessions))
	mux.HandleFunc("DELETE /api/users/{id}/sessions/{sessionID}", a.requirePerm(authorization.PermUsersManage, a.handleAccountSessions))
	mux.HandleFunc("POST /api/users/invite", a.requirePerm(authorization.PermUsersManage, a.handleUserInvite))
	mux.HandleFunc("POST /api/users/{id}/role", a.requirePerm(authorization.PermUsersManage, a.handleUserRole))
	mux.HandleFunc("POST /api/users/{id}/disable", a.requirePerm(authorization.PermUsersManage, a.handleUserDisable))
	mux.HandleFunc("POST /api/users/{id}/revoke-sessions", a.requirePerm(authorization.PermUsersManage, a.handleUserRevoke))
	mux.HandleFunc("DELETE /api/users/{id}", a.requirePerm(authorization.PermUsersManage, a.handleUserDelete))

	// --- servers ------------------------------------------------------------
	mux.HandleFunc("GET /api/roles/permissions", a.requirePerm(authorization.PermRolesManage, a.handleRolePermissions))
	mux.HandleFunc("PUT /api/roles/{role}/permissions", a.requirePerm(authorization.PermRolesManage, a.handleRolePermissionsUpdate))

	// --- Playit.gg ----------------------------------------------------------
	mux.HandleFunc("GET /api/playit", a.requirePerm(authorization.PermPlayitManage, a.playitRequest(a.handlePlayitGet)))
	mux.HandleFunc("PUT /api/playit", a.requirePerm(authorization.PermPlayitManage, a.playitRequest(a.handlePlayitUpdate)))
	mux.HandleFunc("POST /api/playit/claim", a.requirePerm(authorization.PermPlayitManage, a.playitRequest(a.handlePlayitClaimStart)))
	mux.HandleFunc("DELETE /api/playit/claim", a.requirePerm(authorization.PermPlayitManage, a.playitRequest(a.handlePlayitClaimCancel)))
	mux.HandleFunc("POST /api/playit/claim/poll", a.requirePerm(authorization.PermPlayitManage, a.playitRequest(a.handlePlayitClaimPoll)))
	mux.HandleFunc("POST /api/playit/account/logout", a.requirePerm(authorization.PermPlayitManage, a.playitRequest(a.handlePlayitAccountLogout)))
	mux.HandleFunc("POST /api/playit/tunnel", a.requirePerm(authorization.PermPlayitManage, a.playitRequest(a.handlePlayitTunnel)))
	mux.HandleFunc("PUT /api/playit/tunnel/target", a.requirePerm(authorization.PermPlayitManage, a.handlePlayitTunnelTarget))
	mux.HandleFunc("DELETE /api/playit/tunnel/target/{id}", a.requirePerm(authorization.PermPlayitManage, a.handlePlayitPortTargetDelete))
	mux.HandleFunc("PUT /api/playit/tunnel/assignment", a.requirePerm(authorization.PermPlayitManage, a.playitRequest(a.handlePlayitTunnelAssignment)))
	mux.HandleFunc("POST /api/playit/named-tunnels", a.requirePerm(authorization.PermPlayitManage, a.handlePlayitNamedTunnel))
	mux.HandleFunc("DELETE /api/playit/named-tunnels/{id}", a.requirePerm(authorization.PermPlayitManage, a.handlePlayitNamedTunnel))
	mux.HandleFunc("DELETE /api/playit/tunnel", a.requirePerm(authorization.PermPlayitManage, a.playitRequest(a.handlePlayitTunnelDelete)))
	mux.HandleFunc("PUT /api/playit/external", a.requirePerm(authorization.PermPlayitManage, a.playitRequest(a.handlePlayitExternal)))
	mux.HandleFunc("DELETE /api/playit/external", a.requirePerm(authorization.PermPlayitManage, a.playitRequest(a.handlePlayitExternal)))
	mux.HandleFunc("POST /api/playit/guest-login", a.requirePerm(authorization.PermPlayitManage, a.playitRequest(a.handlePlayitGuestLogin)))
	mux.HandleFunc("POST /api/playit/refresh", a.requirePerm(authorization.PermPlayitManage, a.playitRequest(a.handlePlayitRefresh)))
	mux.HandleFunc("GET /api/playit/agent", a.requirePerm(authorization.PermPlayitManage, a.handlePlayitAgentName))
	mux.HandleFunc("PUT /api/playit/agent", a.requirePerm(authorization.PermPlayitManage, a.playitRequest(a.handlePlayitAgentRename)))

	// --- notification bots -------------------------------------------------
	mux.HandleFunc("GET /api/bots", a.requirePerm(authorization.PermBotsManage, a.handleBotList))
	mux.HandleFunc("GET /api/bots/options", a.requirePerm(authorization.PermBotsManage, a.handleBotOptions))
	mux.HandleFunc("POST /api/bots", a.requirePerm(authorization.PermBotsManage, a.handleBotCreate))
	mux.HandleFunc("POST /api/bots/telegram/discover", a.requirePerm(authorization.PermBotsManage, a.handleBotTelegramDiscover))
	mux.HandleFunc("PATCH /api/bots/{id}", a.requirePerm(authorization.PermBotsManage, a.handleBotUpdate))
	mux.HandleFunc("POST /api/bots/{id}/destinations/{destination}/approve", a.requirePerm(authorization.PermBotsManage, a.handleBotDestinationApproval))
	mux.HandleFunc("PATCH /api/bots/{id}/destinations/{destination}/events", a.requirePerm(authorization.PermBotsManage, a.handleBotDestinationEvents))
	mux.HandleFunc("DELETE /api/bots/{id}", a.requirePerm(authorization.PermBotsManage, a.handleBotDelete))
	mux.HandleFunc("POST /api/bots/{id}/routes", a.requirePerm(authorization.PermBotsManage, a.handleBotRoute))
	mux.HandleFunc("PATCH /api/bots/{id}/routes/{route}", a.requirePerm(authorization.PermBotsManage, a.handleBotRoute))
	mux.HandleFunc("DELETE /api/bots/{id}/routes/{route}", a.requirePerm(authorization.PermBotsManage, a.handleBotRoute))
	mux.HandleFunc("POST /api/bots/{id}/routes/{route}/test", a.requirePerm(authorization.PermBotsManage, a.handleBotRoute))
	mux.HandleFunc("POST /api/bots/{id}/test", a.requirePerm(authorization.PermBotsManage, a.handleBotTest))
	mux.HandleFunc("GET /api/bots/{id}/invite", a.requirePerm(authorization.PermBotsManage, a.handleBotInvite))
	mux.HandleFunc("POST /api/bots/{id}/telegram/discover", a.requirePerm(authorization.PermBotsManage, a.handleBotTelegramDiscoverExisting))
	mux.HandleFunc("GET /api/bots/{id}/telegram/destinations/{destination}/photo", a.requirePerm(authorization.PermBotsManage, a.handleBotTelegramGroupPhoto))

	mux.HandleFunc("GET /api/servers", a.requirePerm(authorization.PermServerView, a.handleServerList))
	mux.HandleFunc("POST /api/server-directories", a.requirePerm(authorization.PermImportManage, a.handleLinkDirectory))
	mux.HandleFunc("DELETE /api/server-directories/{id}", a.requirePerm(authorization.PermImportManage, a.handleUnlinkDirectory))
	mux.HandleFunc("POST /api/server-directories/{id}/dismiss", a.requirePerm(authorization.PermImportManage, a.handleDismissDirectoryNotice))
	mux.HandleFunc("GET /api/server-directories/{id}/projects", a.requirePerm(authorization.PermImportManage, a.handleDiscoverDirectory))
	mux.HandleFunc("POST /api/server-directories/{id}/discover", a.requirePerm(authorization.PermImportManage, a.handleDiscoverDirectory))
	mux.HandleFunc("POST /api/server-directories/{id}/projects", a.requirePerm(authorization.PermImportManage, a.handleLinkDirectoryProject))
	mux.HandleFunc("PATCH /api/servers/{id}/game", a.requirePerm(authorization.PermImportManage, a.handleChangeLinkedGame))
	mux.HandleFunc("POST /api/servers", a.requirePerm(authorization.PermImportManage, a.handleServerCreate))
	mux.HandleFunc("GET /api/servers/{id}", a.requirePerm(authorization.PermServerView, a.handleServerGet))
	mux.HandleFunc("GET /api/servers/{id}/download", a.requirePerm(authorization.PermFilesManage, a.handleServerDownload))
	mux.HandleFunc("POST /api/servers/{id}/move", a.requirePerm(authorization.PermImportManage, a.handleServerMove))
	mux.HandleFunc("POST /api/servers/{id}/duplicate", a.requirePerm(authorization.PermImportManage, a.handleServerDuplicate))
	mux.HandleFunc("GET /api/servers/{id}/update", a.requirePerm(authorization.PermImportManage, a.handleServerUpdateOptions))
	mux.HandleFunc("GET /api/servers/{id}/hytale-update", a.requirePerm(authorization.PermConsoleUse, a.handleHytaleUpdate))
	mux.HandleFunc("POST /api/servers/{id}/hytale-update/{action}", a.requirePerm(authorization.PermConsoleUse, a.handleHytaleUpdate))
	mux.HandleFunc("POST /api/servers/{id}/update/prepare", a.requirePerm(authorization.PermImportManage, a.handlePrepareServerUpdate))
	mux.HandleFunc("POST /api/servers/{id}/update/{updateID}/apply", a.requirePerm(authorization.PermImportManage, a.handleApplyServerUpdate))
	mux.HandleFunc("DELETE /api/servers/{id}/update/{updateID}", a.requirePerm(authorization.PermImportManage, a.handleDiscardServerUpdate))
	mux.HandleFunc("POST /api/servers/{id}/update/rollback", a.requirePerm(authorization.PermImportManage, a.handleRollbackServerUpdate))
	mux.HandleFunc("GET /api/servers/{id}/world.zip", a.requirePerm(authorization.PermFilesManage, a.handleWorldDownload))
	// World reset deletes world data, like duplicate and delete. It uses
	// the project-management permission the catalog describes, not
	// configuration management.
	mux.HandleFunc("POST /api/servers/{id}/world/reset", a.requirePerm(authorization.PermImportManage, a.handleWorldReset))
	mux.HandleFunc("PATCH /api/servers/{id}", a.requirePerm(authorization.PermConfigManage, a.handleServerUpdate))
	mux.HandleFunc("DELETE /api/servers/{id}", a.requirePerm(authorization.PermImportManage, a.handleServerDelete))
	mux.HandleFunc("POST /api/servers/{id}/select", a.requirePerm(authorization.PermConfigManage, a.handleServerSelect))
	mux.HandleFunc("GET /api/servers/{id}/icon", a.requirePerm(authorization.PermServerView, a.handleIconGet))
	mux.HandleFunc("POST /api/servers/{id}/icon", a.requirePerm(authorization.PermIconManage, a.handleIconUpload))
	mux.HandleFunc("DELETE /api/servers/{id}/icon", a.requirePerm(authorization.PermIconManage, a.handleIconDelete))
	mux.HandleFunc("GET /api/servers/{id}/detect", a.requirePerm(authorization.PermConfigManage, a.handleServerDetect))
	mux.HandleFunc("POST /api/servers/slug-preview", a.requirePerm(authorization.PermImportManage, a.handleSlugPreview))

	// --- imports ------------------------------------------------------------
	mux.HandleFunc("POST /api/imports/hytale", a.requirePerm(authorization.PermImportManage, a.handleHytaleDownload))
	mux.HandleFunc("GET /api/imports/hytale/{id}", a.requirePerm(authorization.PermImportManage, a.handleHytaleDownload))
	mux.HandleFunc("POST /api/imports/upload", a.requirePerm(authorization.PermImportManage, a.handleImportUpload))
	mux.HandleFunc("POST /api/imports/url", a.requirePerm(authorization.PermImportManage, a.handleImportURL))
	mux.HandleFunc("POST /api/imports/local-archive", a.requirePerm(authorization.PermImportManage, a.handleImportLocal))
	mux.HandleFunc("POST /api/imports/existing-directory", a.requirePerm(authorization.PermImportManage, a.handleImportExisting))
	a.serverRoute(mux, "GET", "/api/operations", "operations", authorization.PermServerView, a.handleOperationList)
	a.serverRoute(mux, "POST", "/api/operations/{id}/cancel", "operations/{id}/cancel", authorization.PermImportManage, a.handleOperationCancel)
	a.serverRoute(mux, "PUT", "/api/operations/{id}/download", "operations/{id}/download", authorization.PermImportManage, a.handleOperationDownload)

	// --- lifecycle ----------------------------------------------------------
	a.serverRoute(mux, "POST", "/api/server/start", "start", authorization.PermServerStart, a.handleStart)
	a.serverRoute(mux, "POST", "/api/server/stop", "stop", authorization.PermServerStop, a.handleStop)
	a.serverRoute(mux, "POST", "/api/server/restart", "restart", authorization.PermServerRestart, a.handleRestart)
	a.serverRoute(mux, "POST", "/api/server/force-stop", "force-stop", authorization.PermServerForceStop, a.handleForceStop)
	a.serverRoute(mux, "GET", "/api/server/status", "status", authorization.PermServerView, a.handleStatus)
	a.serverRoute(mux, "GET", "/api/server/diagnostics", "diagnostics", authorization.PermServerView, a.handleDiagnostics)
	a.serverRoute(mux, "POST", "/api/server/command", "command", authorization.PermConsoleUse, a.handleCommand)

	// --- players ------------------------------------------------------------
	mux.HandleFunc("GET /api/players/avatar", a.requirePerm(authorization.PermPlayersView, a.handlePlayerAvatar))
	a.serverRoute(mux, "GET", "/api/players", "players", authorization.PermPlayersView, a.handlePlayerList)
	a.serverRoute(mux, "POST", "/api/players/action", "players/action", authorization.PermPlayersManage, a.handlePlayerAction)

	// --- monitoring ---------------------------------------------------------
	a.serverRoute(mux, "GET", "/api/metrics", "metrics", authorization.PermPerformanceView, a.handleMetrics)
	mux.HandleFunc("GET /api/metrics/host", a.requirePerm(authorization.PermPerformanceView, a.handleHostPerformance))
	mux.HandleFunc("GET /api/metrics/storage", a.requirePerm(authorization.PermPerformanceView, a.handlePerformanceStorage))
	mux.HandleFunc("GET /api/metrics/internet", a.requirePerm(authorization.PermPerformanceView, a.handlePerformanceInternet))
	mux.HandleFunc("POST /api/metrics/internet/refresh", a.requirePerm(authorization.PermPerformanceView, a.handlePerformanceInternet))
	mux.HandleFunc("POST /api/metrics/internet/speed-test", a.requirePerm(authorization.PermPerformanceTest, a.handlePerformanceSpeedTest))
	a.serverRoute(mux, "GET", "/api/overview", "overview", authorization.PermServerView, a.handleOverview)
	mux.HandleFunc("GET /api/servers/{serverID}/console/history", a.requirePerm(authorization.PermConsoleView, a.handleConsoleHistory))
	mux.HandleFunc("GET /api/game-types", a.requirePerm(authorization.PermServerView, a.handleGameTypes))
	mux.HandleFunc("GET /api/official-versions", a.requirePerm(authorization.PermImportManage, a.handleOfficialVersions))
	mux.HandleFunc("POST /api/servers/official", a.requirePerm(authorization.PermImportManage, a.handleCreateOfficial))
	mux.HandleFunc("POST /api/imports/vanilla-java", a.requirePerm(authorization.PermImportManage, a.handleInstallVanilla))

	// --- files --------------------------------------------------------------
	a.serverRoute(mux, "GET", "/api/files", "files", authorization.PermFilesManage, a.handleFileList)
	a.serverRoute(mux, "GET", "/api/files/path", "files/path", authorization.PermFilesManage, a.handleFilePath)
	a.serverRoute(mux, "GET", "/api/files/content", "files/content", authorization.PermFilesManage, a.handleFileRead)
	a.serverRoute(mux, "POST", "/api/files/content", "files/content", authorization.PermFilesManage, a.handleFileWrite)
	a.serverRoute(mux, "POST", "/api/files/mkdir", "files/mkdir", authorization.PermFilesManage, a.handleFileMkdir)
	a.serverRoute(mux, "POST", "/api/files/copy-file", "files/copy-file", authorization.PermFilesManage, a.handleFileCopy)
	a.serverRoute(mux, "POST", "/api/files/rename", "files/rename", authorization.PermFilesManage, a.handleFileRename)
	a.serverRoute(mux, "POST", "/api/files/delete", "files/delete", authorization.PermFilesManage, a.handleFileDelete)
	a.serverRoute(mux, "POST", "/api/files/upload", "files/upload", authorization.PermFilesManage, a.handleFileUpload)
	a.serverRoute(mux, "GET", "/api/files/download", "files/download", authorization.PermFilesManage, a.handleFileDownload)
	a.serverRoute(mux, "GET", "/api/files/preview", "files/preview", authorization.PermFilesManage, a.handleFilePreview)

	// --- configuration ------------------------------------------------------
	a.serverRoute(mux, "GET", "/api/configuration", "configuration", authorization.PermConfigManage, a.handleConfigGet)
	a.serverRoute(mux, "GET", "/api/configuration/secrets", "configuration/secrets", authorization.PermConfigManage, a.handleConfigSecrets)
	a.serverRoute(mux, "POST", "/api/configuration/jvm", "configuration/jvm", authorization.PermConfigManage, a.handleConfigJVM)
	a.serverRoute(mux, "POST", "/api/configuration/startup-script", "configuration/startup-script", authorization.PermConfigManage, a.handleConfigStartup)
	a.serverRoute(mux, "POST", "/api/configuration/property", "configuration/property", authorization.PermConfigManage, a.handleConfigProperty)
	a.serverRoute(mux, "POST", "/api/configuration/eula", "configuration/eula", authorization.PermConfigManage, a.handleConfigEULA)
	a.serverRoute(mux, "GET", "/api/configuration/gamerules", "configuration/gamerules", authorization.PermConfigManage, a.handleGameRulesGet)
	a.serverRoute(mux, "POST", "/api/configuration/gamerules", "configuration/gamerules", authorization.PermConfigManage, a.handleGameRuleDesired)
	a.serverRoute(mux, "POST", "/api/configuration/gamerules/apply", "configuration/gamerules/apply", authorization.PermConfigManage, a.handleGameRuleApply)
	a.serverRoute(mux, "POST", "/api/configuration/bedrock-packs", "configuration/bedrock-packs", authorization.PermConfigManage, a.handleBedrockPacks)
	a.serverRoute(mux, "POST", "/api/configuration/bedrock-scale", "configuration/bedrock-scale", authorization.PermConfigManage, a.handleBedrockScale)
	a.serverRoute(mux, "POST", "/api/configuration/limits", "configuration/limits", authorization.PermConfigManage, a.handleConfigLimits)
	mux.HandleFunc("GET /api/java", a.requirePerm(authorization.PermConfigManage, a.handleJavaList))

	// --- backups ------------------------------------------------------------
	mux.HandleFunc("GET /api/backups/storage", a.requirePerm(authorization.PermBackupsView, a.handleBackupsStorage))
	mux.HandleFunc("GET /api/backups/progress", a.requirePerm(authorization.PermBackupsView, a.handleBackupProgress))
	a.serverRoute(mux, "GET", "/api/backups", "backups", authorization.PermBackupsView, a.handleBackupList)
	a.serverRoute(mux, "GET", "/api/backups/preview", "backups/preview", authorization.PermBackupsCreate, a.handleBackupPreview)
	a.serverRoute(mux, "POST", "/api/backups", "backups", authorization.PermBackupsCreate, a.handleBackupCreate)
	a.serverRoute(mux, "POST", "/api/backups/{id}/verify", "backups/{id}/verify", authorization.PermBackupsCreate, a.handleBackupVerify)
	mux.HandleFunc("GET /api/servers/{serverID}/backups/{id}/download", a.requirePerm(authorization.PermBackupsView,
		a.requirePerm(authorization.PermFilesManage, a.handleBackupDownload)))
	a.serverRoute(mux, "POST", "/api/backups/{id}/restore", "backups/{id}/restore", authorization.PermBackupsRestore, a.handleBackupRestore)
	a.serverRoute(mux, "POST", "/api/backups/{id}/protect", "backups/{id}/protect", authorization.PermBackupsCreate, a.handleBackupProtect)
	a.serverRoute(mux, "DELETE", "/api/backups/{id}", "backups/{id}", authorization.PermBackupsCreate, a.handleBackupDelete)

	mux.HandleFunc("GET /api/servers/{serverID}/backups/retention", a.requirePerm(authorization.PermBackupsView, a.handleRetention))
	mux.HandleFunc("PATCH /api/servers/{serverID}/backups/retention", a.requirePerm(authorization.PermBackupsCreate, a.handleRetention))
	mux.HandleFunc("POST /api/servers/{serverID}/backups/{id}/restore-as-new", a.requirePerm(authorization.PermBackupsRestore, a.handleRestoreAsNew))
	mux.HandleFunc("PATCH /api/servers/{serverID}/connection", a.requirePerm(authorization.PermConfigManage, a.handleConnection))

	// --- schedules ----------------------------------------------------------
	a.serverRoute(mux, "GET", "/api/schedules", "schedules", authorization.PermSchedulesManage, a.handleScheduleList)
	a.serverRoute(mux, "POST", "/api/schedules", "schedules", authorization.PermSchedulesManage, a.handleScheduleCreate)
	a.serverRoute(mux, "PATCH", "/api/schedules/{id}", "schedules/{id}", authorization.PermSchedulesManage, a.handleScheduleUpdate)
	a.serverRoute(mux, "DELETE", "/api/schedules/{id}", "schedules/{id}", authorization.PermSchedulesManage, a.handleScheduleDelete)
	a.serverRoute(mux, "POST", "/api/schedules/{id}/run", "schedules/{id}/run", authorization.PermSchedulesManage, a.handleScheduleRunNow)
	a.serverRoute(mux, "GET", "/api/schedules/{id}/history", "schedules/{id}/history", authorization.PermSchedulesManage, a.handleScheduleHistory)

	// --- activity / host ----------------------------------------------------
	a.serverRoute(mux, "GET", "/api/activity", "activity", authorization.PermActivityView, a.handleActivity)
	// The server's own timeline. Unlike the audit trail this is what the
	// server did rather than what a person did, so anyone who can see the
	// dashboard can see it.
	a.serverRoute(mux, "GET", "/api/events", "events", authorization.PermServerView, a.handleEvents)
	mux.HandleFunc("GET /api/system/lifecycle", a.requireAuth(a.handleLifecycle))
	mux.HandleFunc("POST /api/system/lifecycle", a.requireAuth(a.handleLifecycle))
	mux.HandleFunc("GET /api/system/startup", a.requireAuth(a.handleStartup))
	mux.HandleFunc("PUT /api/system/startup", a.requireAuth(a.handleStartup))
	mux.HandleFunc("GET /api/system/update", a.requireAuth(a.handleUpdateCheck))
	mux.HandleFunc("POST /api/system/update/check", a.requireAuth(a.handleUpdateCheck))
	mux.HandleFunc("GET /api/host", a.requirePerm(authorization.PermHostView, a.handleHost))
	mux.HandleFunc("GET /api/version", a.requireAuth(a.handleVersion))
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, 200, map[string]bool{"ok": true})
	})

	// --- websocket ----------------------------------------------------------
	mux.HandleFunc("GET /api/ws", a.handleWS)
	mux.HandleFunc("GET /api/servers/{serverID}/ws", a.handleWS)

	// --- frontend -----------------------------------------------------------
	mux.Handle("/", a.spaHandler())

	return a.secureHeaders(a.restrictTrustedLAN(a.proxyIdentity(apiMethodGuard(mux, a.csrfProtect(bodyProgressDeadline(bodyStallTimeout, headAsRead(mux)))))))
}

// ---------------------------------------------------------------------------
// auth
// ---------------------------------------------------------------------------

func (a *App) handleCSRF(w http.ResponseWriter, r *http.Request) {
	tok := a.issueCSRF(w, r)
	writeJSON(w, 200, map[string]string{"csrf": tok})
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username       string `json:"username"`
		Password       string `json:"password"`
		Code           string `json:"code"`
		TurnstileToken string `json:"turnstile_token"`
	}
	if err := readJSON(r, &req, 1<<16); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	if !a.verifyTurnstileLogin(w, r, req.TurnstileToken) {
		return
	}
	u, err := a.Auth.Login(req.Username, req.Password, req.Code, remoteIP(r))
	if err != nil {
		status := 401
		if errors.Is(err, auth.ErrInvalidCredentials) {
			a.audit(0, "", "login_failed", "", "", remoteIP(r))
		}
		if errors.Is(err, auth.ErrRateLimited) {
			status = 429
		} else if !errors.Is(err, auth.ErrInvalidCredentials) {
			writeErr(w, 500, errors.New("sign-in temporarily unavailable"))
			return
		}
		writeErr(w, status, err)
		return
	}
	sess, err := a.Auth.CreateSession(u, remoteIP(r), r.UserAgent())
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	a.setSessionCookie(w, r, sess.Token, sess.ExpiresAt)
	a.writeCSRF(w, r, a.sessionCSRF(sess.Token))
	a.audit(u.ID, u.Username, "login_success", "", "", remoteIP(r))
	writeJSON(w, 200, map[string]any{
		"id": u.ID, "username": u.Username, "role": u.Role,
		"permissions": a.permissions(u.Role), "host_os": runtime.GOOS,
	})
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := a.Auth.RevokeSession(c.Value); err != nil {
			writeErr(w, 500, err)
			return
		}
		a.Hub.DisconnectSession(auth.HashToken(c.Value))
	}
	a.clearSessionCookie(w, r)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleMe(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	writeJSON(w, 200, map[string]any{
		"id": u.ID, "username": u.Username, "role": u.Role,
		"permissions": a.permissions(u.Role), "host_os": runtime.GOOS,
	})
}

// invitation activation ------------------------------------------------------

func (a *App) handleInvitationCheck(w http.ResponseWriter, r *http.Request) {
	role, _, err := a.Auth.CheckInvitation(r.PathValue("token"))
	if err != nil {
		writeErr(w, 404, errors.New("invitation is invalid or expired"))
		return
	}
	writeJSON(w, 200, map[string]any{"role": role})
}

// handleInvitationTOTP issues a fresh TOTP secret for the enrollment page.
func (a *App) handleInvitationTOTP(w http.ResponseWriter, r *http.Request) {
	if _, _, err := a.Auth.CheckInvitation(r.PathValue("token")); err != nil {
		writeErr(w, 404, errors.New("invitation is invalid or expired"))
		return
	}
	var req struct {
		Username string `json:"username"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	secret, err := a.Auth.BeginEnrollment(r.PathValue("token"), req.Username)
	if err != nil {
		writeErr(w, 400, errors.New("check your username and invitation"))
		return
	}
	uri := auth.TOTPProvisioningURI(req.Username, secret)
	out := map[string]string{"secret": secret, "uri": uri}
	// The QR is rendered server-side as SVG so the browser needs no QR library
	// and the enrolment page keeps working offline. Failure is not fatal: the
	// activation page falls back to the secret and URI it already shows.
	if svg, err := qrcode.SVG(uri, 4); err == nil {
		out["qr_svg"] = svg
	}
	writeJSON(w, 200, out)
}

func (a *App) handleInvitationActivate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Secret   string `json:"totp_secret"`
		Code     string `json:"totp_code"`
	}
	if err := readJSON(r, &req, 1<<16); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	u, recovery, err := a.Auth.ActivateInvitation(r.PathValue("token"), req.Username, req.Password, req.Secret, req.Code)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	a.audit(u.ID, u.Username, "invitation_used", "", "", remoteIP(r))
	writeJSON(w, 200, map[string]any{"username": u.Username, "recovery_codes": recovery})
}

// ---------------------------------------------------------------------------
// users
// ---------------------------------------------------------------------------

func (a *App) handleUserList(w http.ResponseWriter, r *http.Request) {
	users, err := a.Auth.ListUsers()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, users)
}

func (a *App) handleUserInvite(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var req struct {
		Role string `json:"role"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	role := authorization.Role(req.Role)
	switch role {
	case authorization.RoleAdmin, authorization.RoleMember, authorization.RoleViewer:
	default:
		writeErr(w, 400, errors.New("role must be Admin, Member or Viewer"))
		return
	}
	if !authorization.CanInviteRole(u.Role, role) {
		writeErr(w, 403, errors.New("only an Owner can invite an Admin"))
		return
	}
	inv, err := a.Auth.CreateInvitationBySession(u.ID, a.actorSession(r), role, 72*time.Hour)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			writeErr(w, 401, err)
			return
		}
		if errors.Is(err, auth.ErrGrantDenied) {
			writeErr(w, 403, err)
			return
		}
		writeErr(w, 500, err)
		return
	}
	a.audit(u.ID, u.Username, "invitation_created", string(role), "", remoteIP(r))
	writeJSON(w, 200, map[string]any{
		"token":           inv.Token,
		"role":            inv.Role,
		"expires_at":      inv.ExpiresAt.Format(time.RFC3339),
		"activation_path": "/activate/" + inv.Token,
	})
}

func (a *App) targetUser(r *http.Request) (*auth.User, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return nil, errors.New("invalid user id")
	}
	return a.Auth.UserByID(id)
}

func (a *App) handleUserRole(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	target, err := a.targetUser(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	var req struct {
		Role string `json:"role"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	newRole := authorization.Role(req.Role)
	if !authorization.CanManageUser(actor.Role, actor.ID, target.Role, target.ID, &newRole) {
		writeErr(w, 403, errors.New("permission denied"))
		return
	}
	if err := a.Auth.SetRoleBySession(actor.ID, a.actorSession(r), target.ID, newRole); err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			writeErr(w, 401, err)
			return
		}
		if errors.Is(err, auth.ErrGrantDenied) {
			writeErr(w, 403, err)
			return
		}
		writeErr(w, 400, err)
		return
	}
	a.Hub.DisconnectUser(target.ID)
	a.audit(actor.ID, actor.Username, "role_changed", target.Username, string(newRole), remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleUserDisable(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	target, err := a.targetUser(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	var req struct {
		Disabled bool `json:"disabled"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	if !authorization.CanManageUser(actor.Role, actor.ID, target.Role, target.ID, nil) || actor.ID == target.ID {
		writeErr(w, 403, errors.New("permission denied"))
		return
	}
	if err := a.Auth.SetDisabledBySession(actor.ID, a.actorSession(r), target.ID, req.Disabled); err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			writeErr(w, 401, err)
			return
		}
		if errors.Is(err, auth.ErrGrantDenied) {
			writeErr(w, 403, err)
			return
		}
		writeErr(w, 400, err)
		return
	}
	a.Hub.DisconnectUser(target.ID)
	a.audit(actor.ID, actor.Username, "account_disabled", target.Username, fmt.Sprint(req.Disabled), remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleUserRevoke(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	target, err := a.targetUser(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	if !authorization.CanManageUser(actor.Role, actor.ID, target.Role, target.ID, nil) && actor.ID != target.ID {
		writeErr(w, 403, errors.New("permission denied"))
		return
	}
	if err := a.Auth.RevokeAllSessionsBySession(actor.ID, a.actorSession(r), target.ID); err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			writeErr(w, 401, err)
			return
		}
		if errors.Is(err, auth.ErrGrantDenied) {
			writeErr(w, 403, err)
			return
		}
		writeErr(w, 500, err)
		return
	}
	a.Hub.DisconnectUser(target.ID)
	a.audit(actor.ID, actor.Username, "sessions_revoked", target.Username, "", remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleUserDelete(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	target, err := a.targetUser(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	if !authorization.CanManageUser(actor.Role, actor.ID, target.Role, target.ID, nil) || actor.ID == target.ID {
		writeErr(w, 403, errors.New("permission denied"))
		return
	}
	if err := a.Auth.DeleteUserBySession(actor.ID, a.actorSession(r), target.ID); err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			writeErr(w, 401, err)
			return
		}
		if errors.Is(err, auth.ErrGrantDenied) {
			writeErr(w, 403, err)
			return
		}
		writeErr(w, 400, err)
		return
	}
	a.Hub.DisconnectUser(target.ID)
	a.audit(actor.ID, actor.Username, "user_deleted", target.Username, "", remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------------------
// servers
// ---------------------------------------------------------------------------

func (a *App) handleServerList(w http.ResponseWriter, r *http.Request) {
	list, err := a.Instances.ListReady()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	directories, err := a.linkedDirectories()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	activeID, _ := a.Instances.ActiveID()
	role := currentUser(r).Role
	canConfigure := a.hasPermission(role, authorization.PermConfigManage)
	states := make(map[int64]map[string]any, len(list))
	servers := make([]any, 0, len(list))
	if !a.hasPermission(role, authorization.PermImportManage) && !a.hasPermission(role, authorization.PermFilesManage) {
		for i := range directories {
			directories[i].Path = ""
		}
	}
	for _, inst := range list {
		states[inst.ID] = a.status(inst.ID)
		if !canConfigure {
			viewerStatus(states[inst.ID])
		}
		inst.DirectoryMissing = inst.ExternalDirectory && errors.Is(a.checkStorage(inst), errStorageUnavailable)
		inst.FolderSizeBytes = a.cachedFolderSize(inst)
		a.fillServerVersions(inst)
		if canConfigure {
			servers = append(servers, inst)
		} else {
			servers = append(servers, viewerInstance(inst))
		}
	}
	writeJSON(w, 200, map[string]any{"servers": servers, "active_id": activeID, "states": states, "directories": directories})
}

type folderSizeEntry struct {
	bytes     *int64
	checkedAt time.Time
	computing bool
}

// cachedFolderSize returns the last computed folder size without blocking
// the server list on walking huge folders; a stale or missing value kicks
// off a background recompute and the next list picks it up.
func (a *App) cachedFolderSize(inst *instance.Instance) *int64 {
	now := time.Now()
	if raw, ok := a.folderSizes.Load(inst.ID); ok {
		entry := raw.(folderSizeEntry)
		if now.Sub(entry.checkedAt) < 5*time.Minute || entry.computing {
			return entry.bytes
		}
	}
	entry := folderSizeEntry{checkedAt: now, computing: true}
	if raw, ok := a.folderSizes.Load(inst.ID); ok {
		entry.bytes = raw.(folderSizeEntry).bytes
	}
	a.folderSizes.Store(inst.ID, entry)
	dir := inst.AbsoluteDir(a.Home)
	go func() {
		size := files.DirSize(dir)
		a.folderSizes.Store(inst.ID, folderSizeEntry{bytes: &size, checkedAt: time.Now()})
	}()
	return entry.bytes
}

func (a *App) fillServerVersions(inst *instance.Instance) {
	if a.checkStorage(inst) != nil {
		return
	}
	dir := inst.AbsoluteDir(a.Home)
	switch inst.ServerType {
	case game.ModdedJava:
		if inst.MinecraftVersion == "" || inst.ModloaderVersion == "" {
			a.fillModpackVersions(inst)
		} else if inst.VersionConfidence == "" {
			inst.VersionConfidence = string(minecraft.ConfidenceConfirmed)
			inst.VersionSource = "stored version"
		}
	case game.VanillaJava, game.PaperJava:
		if inst.ServerType == game.PaperJava {
			if lock, ok := readPaperLock(dir); ok {
				inst.MinecraftVersion = lock.MinecraftVersion
				inst.Modloader, inst.ModloaderVersion = "paper", paperBuildLabel(lock.Build)
				inst.VersionConfidence = string(minecraft.ConfidenceConfirmed)
				inst.VersionSource = "Paper pin (.bonghos/paper-lock.json)"
				break
			}
		}
		// Re-detect every time: a manual jar swap outside the panel must
		// not leave capabilities/Java mapping on a stale stored version.
		detected := minecraft.DetectVanillaVersion(dir)
		switch {
		case inst.MinecraftVersion == "":
			inst.MinecraftVersion = detected.Version
			inst.VersionConfidence = string(detected.Confidence)
			inst.VersionSource = detected.Source
		case detected.Confidence == minecraft.ConfidenceConfirmed && detected.Version != inst.MinecraftVersion:
			inst.VersionDrift = "Stored version " + inst.MinecraftVersion + " but " + detected.Source +
				" proves " + detected.Version + " (changed outside Bonghos?). Version-gated settings now follow " + detected.Version + "."
			inst.MinecraftVersion = detected.Version
			inst.VersionConfidence = string(detected.Confidence)
			inst.VersionSource = detected.Source
		case inst.VersionConfidence == "":
			inst.VersionConfidence = string(minecraft.ConfidenceConfirmed)
			inst.VersionSource = "stored version"
		}
	case game.Bedrock:
		detected := minecraft.DetectBedrockVersion(dir)
		switch {
		case inst.MinecraftVersion == "":
			inst.MinecraftVersion = detected.Version
			inst.GameVersion = detected.Version
			inst.VersionConfidence = string(detected.Confidence)
			inst.VersionSource = detected.Source
		case detected.Version != "" && detected.Version != inst.MinecraftVersion:
			// Bedrock detection is inferred only, so warn about drift
			// without overriding the stored version on inference alone.
			inst.VersionDrift = "Stored version " + inst.MinecraftVersion + " but shipped files suggest " +
				detected.Version + " (" + detected.Source + ", inferred). If you updated Bedrock outside Bonghos, confirm the version; version-gated settings keep following " + inst.MinecraftVersion + " until then."
			if inst.VersionConfidence == "" {
				inst.VersionConfidence = string(minecraft.ConfidenceConfirmed)
				inst.VersionSource = "stored version"
			}
		case inst.VersionConfidence == "":
			inst.VersionConfidence = string(minecraft.ConfidenceConfirmed)
			inst.VersionSource = "stored version"
		}
	case game.Hytale:
		inst.GameVersion = game.HytaleVersion(dir)
	case game.Terraria:
		inst.GameVersion = game.TerrariaVersion(dir)
	}
}

func (a *App) handleSlugPreview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	writeJSON(w, 200, map[string]string{"slug": instance.GenerateSlug(req.Name)})
}

// handleServerCreate creates an empty project shell (used before import).
func (a *App) handleServerCreate(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var req struct {
		DisplayName string `json:"display_name"`
		Slug        string `json:"slug"`
		ServerType  string `json:"server_type"`
	}
	if err := readJSON(r, &req, 1<<16); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	if strings.TrimSpace(req.DisplayName) == "" {
		writeErr(w, 400, errors.New("a project display name is required"))
		return
	}
	slug := req.Slug
	if slug == "" {
		slug = instance.GenerateSlug(req.DisplayName)
	}
	if err := instance.ValidateSlug(slug); err != nil {
		writeErr(w, 400, err)
		return
	}
	p, err := game.Lookup(req.ServerType)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	inst := &instance.Instance{
		Slug: slug, DisplayName: strings.TrimSpace(req.DisplayName),
		ServerType: p.ID, SourceType: "archive-upload",
	}
	if err := a.Instances.Create(inst); err != nil {
		writeErr(w, 409, err)
		return
	}
	if err := os.MkdirAll(inst.AbsoluteDir(a.Home), 0o755); err != nil {
		writeErr(w, 500, err)
		return
	}
	a.audit(u.ID, u.Username, "project_created", slug, "", remoteIP(r))
	writeJSON(w, 200, inst)
}

func (a *App) pathInstance(r *http.Request) (*instance.Instance, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return nil, errors.New("invalid server id")
	}
	return a.Instances.ByID(id)
}

func (a *App) handleServerGet(w http.ResponseWriter, r *http.Request) {
	inst, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	a.fillServerVersions(inst)
	writeJSON(w, 200, a.instanceForRole(currentUser(r).Role, inst))
}

func (a *App) handleServerUpdate(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	inst, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	release, err := operations.WaitServerLock(r.Context(), a.Home, inst.ID)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer release()
	inst, err = a.Instances.ByID(inst.ID)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	var req struct {
		DisplayName                 *string `json:"display_name"`
		StartupScript               *string `json:"startup_script"`
		JavaSelection               *string `json:"java_selection"`
		AutostartEnabled            *bool   `json:"autostart_enabled"`
		BootDelaySeconds            *int    `json:"boot_delay_seconds"`
		RecoverAfterUncleanShutdown *bool   `json:"recover_after_unclean_shutdown"`
		RestartPolicy               *string `json:"restart_policy"`
		RestartDelaySeconds         *int    `json:"restart_delay_seconds"`
	}
	if err := readJSON(r, &req, 1<<16); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	if req.DisplayName != nil && strings.TrimSpace(*req.DisplayName) != "" {
		inst.DisplayName = strings.TrimSpace(*req.DisplayName)
	}
	if req.StartupScript != nil {
		if _, err := game.StartupScript(inst.AbsoluteDir(a.Home), *req.StartupScript); err != nil {
			writeErr(w, 400, err)
			return
		}
		inst.StartupScript = filepath.ToSlash(filepath.Clean(*req.StartupScript))
	}
	if req.JavaSelection != nil {
		if _, err := minecraft.ResolveJava(*req.JavaSelection); err != nil {
			writeErr(w, 400, err)
			return
		}
		inst.JavaSelection = *req.JavaSelection
	}
	if req.AutostartEnabled != nil {
		inst.AutostartEnabled = *req.AutostartEnabled
	}
	if req.BootDelaySeconds != nil && *req.BootDelaySeconds >= 0 {
		inst.BootDelaySeconds = *req.BootDelaySeconds
	}
	if req.RecoverAfterUncleanShutdown != nil {
		inst.RecoverAfterUncleanShutdown = *req.RecoverAfterUncleanShutdown
	}
	if req.RestartPolicy != nil {
		switch *req.RestartPolicy {
		case "never", "on-failure", "always":
			inst.RestartPolicy = *req.RestartPolicy
		default:
			writeErr(w, 400, errors.New("restart policy must be never, on-failure or always"))
			return
		}
	}
	if req.RestartDelaySeconds != nil && *req.RestartDelaySeconds >= 0 {
		inst.RestartDelaySeconds = *req.RestartDelaySeconds
	}
	if err := a.Instances.Update(inst); err != nil {
		writeErr(w, 500, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "project_updated", inst.Slug, "", remoteIP(r))
	writeJSON(w, 200, inst)
}

func (a *App) handleServerDelete(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	// Serialize removal with folder discovery and moves. Both take the
	// directory lock before any per-server locks.
	unlockDirectories, err := operations.WaitRuntimeLock(r.Context(), a.Home, 0, ".link.lock")
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer unlockDirectories()
	inst, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	release, err := operations.WaitServerLock(r.Context(), a.Home, inst.ID)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	defer release()
	offline, err := a.lockOffline(inst.ID)
	if err != nil {
		writeErr(w, 409, errors.New("cannot delete the running project; stop the server first"))
		return
	}
	defer offline()
	a.playitMu.Lock()
	defer a.playitMu.Unlock()
	managed, err := a.Playit.HasManagedTunnel(inst.ID)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	if managed {
		writeErr(w, 409, errors.New("remove this server's managed Playit tunnel before deleting the project"))
		return
	}
	deleteFiles := r.URL.Query().Get("delete_files") == "true"
	if deleteFiles && inst.ExternalDirectory {
		writeErr(w, 409, errors.New("Bonghos can remove the linked server while keeping its files; deselect file deletion"))
		return
	}
	filesDeleted := false
	if deleteFiles {
		filesDeleted, err = a.removeManagedProjectFiles(inst)
		if err != nil {
			a.Logf("delete files for server %d: %v", inst.ID, err)
			writeErr(w, 409, errors.New("could not remove the server files safely; the project was kept"))
			return
		}
	}
	if inst.ExternalDirectory {
		err = a.Instances.DeleteLinked(inst.ID, filepath.Clean(inst.ServerDirectory))
	} else {
		err = a.Instances.Delete(inst.ID)
	}
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "project_deleted", inst.Slug, fmt.Sprintf("files_deleted=%v", filesDeleted), remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true, "files_deleted": filesDeleted})
}

func (a *App) removeManagedProjectFiles(inst *instance.Instance) (bool, error) {
	base := filepath.Join(a.Home, config.DirServers)
	dir := inst.AbsoluteDir(a.Home)
	rel, err := filepath.Rel(base, dir)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return false, errors.New("server directory is outside managed storage")
	}
	resolvedHome, err := filepath.EvalSymlinks(a.Home)
	if err != nil {
		return false, err
	}
	root, err := os.OpenRoot(filepath.Join(resolvedHome, config.DirServers))
	if err != nil {
		return false, err
	}
	defer root.Close()
	info, err := root.Lstat(rel)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false, err
	}
	if !info.IsDir() || resolved != filepath.Join(resolvedHome, config.DirServers, rel) {
		return false, errors.New("server directory no longer matches its managed path")
	}
	if err := a.checkDirectoryOwnership(inst); err != nil {
		return false, err
	}
	if err := root.RemoveAll(rel); err != nil {
		return false, err
	}
	return true, nil
}

func (a *App) handleServerSelect(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	inst, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	if err := a.Instances.SetActive(inst.ID); err != nil {
		writeErr(w, 500, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "project_selected", inst.Slug, "", remoteIP(r))
	a.broadcastStatus(inst.ID)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// handleServerDetect runs startup/JVM detection for the setup UI.
func (a *App) handleServerDetect(w http.ResponseWriter, r *http.Request) {
	inst, err := a.pathInstance(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	dir := inst.AbsoluteDir(a.Home)
	scripts, err := minecraft.DetectStartupScripts(dir, 3)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	var jvm *minecraft.JVMConfig
	if inst.StartupScript != "" {
		jvm, _ = minecraft.DetectJVMConfig(dir, inst.StartupScript)
	} else if len(scripts) > 0 {
		jvm, _ = minecraft.DetectJVMConfig(dir, scripts[0].Path)
	}
	writeJSON(w, 200, map[string]any{
		"scripts": scripts,
		"jvm":     jvm,
		"java":    minecraft.DiscoverJava(),
	})
}

// ---------------------------------------------------------------------------
// lifecycle
// ---------------------------------------------------------------------------

// admissionRequestContext reads the optional confirm_admission flag.
func admissionRequestContext(w http.ResponseWriter, r *http.Request) (context.Context, bool) {
	var req struct {
		ConfirmAdmission bool `json:"confirm_admission"`
	}
	// An empty body is a plain start. Any other decode failure is
	// refused: a confirmation flag populated before an unknown-field
	// or trailing-value error must never confirm admission.
	if err := readJSON(r, &req, 1<<14); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, 400, errors.New("invalid request"))
		return r.Context(), false
	}
	if req.ConfirmAdmission {
		return WithAdmissionConfirmed(r.Context()), true
	}
	return r.Context(), true
}

func writeAdmissionErr(w http.ResponseWriter, err error) bool {
	var confirmErr *admissionConfirmError
	if !errors.As(err, &confirmErr) {
		return false
	}
	writeJSON(w, 409, map[string]any{
		"error": err.Error(), "code": "admission_confirm_required",
		"admission": confirmErr.decision,
	})
	return true
}

func (a *App) handleStart(w http.ResponseWriter, r *http.Request) {
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	runner := a.RunnerFor(inst.ID)
	u := currentUser(r)
	base, ok := admissionRequestContext(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(base, 60*time.Second)
	defer cancel()
	if err := runner.Start(ctx); err != nil {
		if writeAdmissionErr(w, err) {
			return
		}
		writeErr(w, 409, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "server_start", inst.Slug, "", remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleStop(w http.ResponseWriter, r *http.Request) {
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	runner := a.RunnerFor(inst.ID)
	u := currentUser(r)
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(a.Cfg.GracefulStopSeconds+60)*time.Second)
	defer cancel()
	if err := runner.Stop(ctx); err != nil {
		writeErr(w, 409, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "server_stop", inst.Slug, "", remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleRestart(w http.ResponseWriter, r *http.Request) {
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	runner := a.RunnerFor(inst.ID)
	u := currentUser(r)
	base, ok := admissionRequestContext(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(base, time.Duration(a.Cfg.GracefulStopSeconds+120)*time.Second)
	defer cancel()
	if err := runner.Restart(ctx); err != nil {
		if writeAdmissionErr(w, err) {
			return
		}
		writeErr(w, 409, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "server_restart", inst.Slug, "", remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleForceStop(w http.ResponseWriter, r *http.Request) {
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	runner := a.RunnerFor(inst.ID)
	u := currentUser(r)
	var req struct {
		Confirm bool `json:"confirm"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil || !req.Confirm {
		writeErr(w, 400, errors.New("force stop requires explicit confirmation"))
		return
	}
	if err := runner.ForceStop(); err != nil {
		writeErr(w, 409, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "server_force_stop", inst.Slug, "", remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (a *App) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, a.statusForRole(currentUser(r).Role, a.requestServerID(r)))
}

func (a *App) handleCommand(w http.ResponseWriter, r *http.Request) {
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 409, err)
		return
	}
	runner := a.RunnerFor(inst.ID)
	u := currentUser(r)
	var req struct {
		Command string `json:"command"`
	}
	if err := readJSON(r, &req, 1<<14); err != nil {
		writeErr(w, 400, errors.New("invalid request"))
		return
	}
	cmd, err := game.ConsoleCommand(req.Command)
	if err != nil {
		writeErr(w, 400, errors.New("invalid console command"))
		return
	}
	if err := runner.SendCommand(cmd); err != nil {
		writeErr(w, 409, err)
		return
	}
	a.auditServer(inst.ID, u.ID, u.Username, "console_command", inst.Slug, consoleAuditDetail(cmd), remoteIP(r))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------------------
// overview / metrics / host
// ---------------------------------------------------------------------------

func (a *App) handleOverview(w http.ResponseWriter, r *http.Request) {
	role := currentUser(r).Role
	canConfigure := a.hasPermission(role, authorization.PermConfigManage)
	id := a.requestServerID(r)
	st, ps := a.RunnerFor(id).State()
	out := map[string]any{"state": st, "version": Version}
	if ps != nil {
		if canConfigure {
			out["supervisor"] = ps
		} else {
			out["supervisor"] = viewerRuntime(ps)
		}
	}
	if inst, err := a.requestInstance(r); err == nil {
		out["instance"] = a.instanceForRole(role, inst)
		out["eula"] = a.eulaAccepted(inst)
		p, _ := game.Lookup(inst.ServerType)
		dir := inst.AbsoluteDir(a.Home)
		if props, err := game.ReadSettings(dir, p); err == nil {
			out["motd"] = props["motd"]
			if p.ID == game.Bedrock {
				out["motd"] = props["server-name"]
			}
			out["port"] = props["server-port"]
			out["max_players"] = props["max-players"]
			if p.ID == game.Terraria {
				out["port"] = props["port"]
				out["max_players"] = props["maxplayers"]
				if props["maxplayers"] == "" {
					out["max_players"] = "8"
				}
			}
		}
		if p.ID == game.Hytale {
			out["hytale_auth"] = a.RunnerFor(id).hytaleAuthForRun(ps)
			var cfg struct{ MaxPlayers int }
			data, err := security.ReadRegular(dir, p.ConfigurationPath(dir), 2<<20)
			if err == nil && json.Unmarshal(data, &cfg) == nil && cfg.MaxPlayers > 0 {
				out["max_players"] = strconv.Itoa(cfg.MaxPlayers)
			}
		}
	}
	if inst, err := a.requestInstance(r); err == nil {
		p, _ := game.Lookup(inst.ServerType)
		out["game"] = p.Name
		endpoints, _ := p.Endpoints(inst.AbsoluteDir(a.Home))
		if ps != nil && a.RunnerFor(id).Online() && len(ps.Endpoints) > 0 {
			endpoints = ps.Endpoints
		}
		if canConfigure {
			out["endpoints"] = endpoints
		} else {
			out["endpoints"] = viewerEndpoints(endpoints)
		}
		out["player_management"] = p.MinecraftJava || p.ID == game.Hytale || p.ID == game.Terraria
		out["public_address"], out["playit_address"] = a.publicEndpoints(inst.ID)
		if ip := localLANIPv4(a.Cfg.BindAddress); ip != "" && a.hasPermission(role, authorization.PermHostView) {
			out["lan_ip"] = ip
		}
		status := a.statusForRole(role, inst.ID)
		out["reason"] = status["reason"]
		out["state"] = status["state"]
	}
	if a.hasPermission(currentUser(r).Role, authorization.PermPerformanceView) {
		out["sample"] = a.collectSample(id)
	}

	// last backup
	if inst, err := a.requestInstance(r); err == nil {
		if a.hasPermission(currentUser(r).Role, authorization.PermBackupsView) {
			if list, err := a.Backups.List(inst.ID); err == nil && len(list) > 0 {
				out["last_backup"] = list[0]
			}
		}
		if scheds, err := a.Sched.List(inst.ID); err == nil && a.hasPermission(role, authorization.PermSchedulesManage) {
			var next *time.Time
			for _, s := range scheds {
				if !s.Enabled || s.NextRunAt == "" {
					continue
				}
				if t, err := time.Parse(time.RFC3339, s.NextRunAt); err == nil {
					if next == nil || t.Before(*next) {
						next = &t
					}
				}
			}
			if next != nil {
				out["next_schedule_at"] = next.Format(time.RFC3339)
			}
		}
	}
	if address := a.playitAddress(id); address != "" {
		out["playit_address"] = address
	}
	writeJSON(w, 200, out)
}

func localLANIPv4(bindAddress string) string {
	if ip := net.ParseIP(bindAddress); ip != nil && !ip.IsLoopback() && !ip.IsUnspecified() {
		if ipv4 := ip.To4(); ipv4 != nil {
			return ipv4.String()
		}
	}
	if conn, err := net.DialTimeout("udp", "8.8.8.8:80", 100*time.Millisecond); err == nil {
		defer conn.Close()
		if address, ok := conn.LocalAddr().(*net.UDPAddr); ok {
			if ipv4 := address.IP.To4(); ipv4 != nil && !ipv4.IsLoopback() && !ipv4.IsUnspecified() {
				return ipv4.String()
			}
		}
	}

	var fallback string
	interfaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, address := range addresses {
			ip, _, err := net.ParseCIDR(address.String())
			if err != nil || ip.IsLoopback() {
				continue
			}
			ipv4 := ip.To4()
			if ipv4 == nil || ipv4.IsLinkLocalUnicast() {
				continue
			}
			if ipv4.IsPrivate() {
				return ipv4.String()
			}
			if fallback == "" {
				fallback = ipv4.String()
			}
		}
	}
	return fallback
}

func (a *App) handleMetrics(w http.ResponseWriter, r *http.Request) {
	hours := 1
	if h, err := strconv.Atoi(r.URL.Query().Get("hours")); err == nil && h > 0 && h <= 24*14 {
		hours = h
	}
	samples, err := monitoring.History(a.DB, a.requestServerID(r), time.Now().Add(-time.Duration(hours)*time.Hour), 5000)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, samples)
}

// directLANAddress only reports a private endpoint served by this panel.
// A configured secondary listener may still be retrying its bind at startup.
func (a *App) directLANAddress(ctx context.Context, lanIP string) string {
	local, _ := ctx.Value(http.LocalAddrContextKey).(*net.TCPAddr)
	if local != nil && local.Port == a.Cfg.Port && local.IP.IsPrivate() {
		// This request itself reached the panel over that interface.
		return local.String()
	}
	ip := net.ParseIP(a.Cfg.BindAddress)
	switch {
	case a.lanListening.Load():
		ip = net.ParseIP(a.Cfg.LANBindAddress)
	case ip.IsUnspecified():
		ip = net.ParseIP(lanIP)
	}
	if !ip.IsPrivate() {
		return ""
	}
	// For a localhost or proxy request, verify the socket from the host.
	// Binding the source to the same IP also checks that it is still local.
	addr := net.JoinHostPort(ip.String(), strconv.Itoa(a.Cfg.Port))
	dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: ip}, Timeout: 350 * time.Millisecond}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return ""
	}
	conn.Close()
	return addr
}

func (a *App) handleHost(w http.ResponseWriter, r *http.Request) {
	memT, memA := monitoring.HostMemory()
	diskT, diskF := monitoring.DiskUsage(a.Home)
	lanIP := localLANIPv4(a.Cfg.BindAddress)
	systemdAvailable := systemd.Available()
	panelServiceState := ""
	if systemdAvailable {
		panelServiceState = systemd.State(systemd.ServiceControlPlane)
	}
	out := map[string]any{
		"bind_address":          a.Cfg.BindAddress,
		"lan_bind_address":      a.Cfg.LANBindAddress,
		"lan_ip":                lanIP,
		"port":                  a.Cfg.Port,
		"home":                  a.Home,
		"mem_total":             memT,
		"mem_available":         memA,
		"disk_total":            diskT,
		"disk_free":             diskF,
		"load1":                 monitoring.LoadAvg(),
		"systemd":               systemdAvailable,
		"service_bonghos_name":  systemd.ServiceControlPlane,
		"service_bonghos_state": panelServiceState,
		"running_servers":       a.runningServerCount(),
		"version":               Version,
		"note":                  "Local listening does not prove public accessibility. Port forwarding, firewalls and tunnels remain your responsibility.",
	}
	if runtime.GOOS == "windows" {
		out["service_bonghos_name"] = ""
		if host.InService() {
			out["windows_service"] = true
			out["service_bonghos_name"] = "Bonghos"
			out["service_bonghos_state"] = "active"
		}
	}
	if r.URL.Query().Get("check_lan") == "1" {
		out["direct_lan_address"] = a.directLANAddress(r.Context(), lanIP)
	}
	// Keep legacy status text for callers already allowed to read it. The
	// About section uses the short state, which never includes journal logs.
	if runtime.GOOS == "linux" && a.hasPermission(currentUser(r).Role, authorization.PermConfigManage) {
		out["service_bonghos"] = systemd.Status(systemd.ServiceControlPlane)
		out["service_minecraft"] = systemd.Status(systemd.ServiceMinecraft)
	}
	writeJSON(w, 200, out)
}

func (a *App) handleVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]string{"version": Version})
}

// ---------------------------------------------------------------------------
// activity
// ---------------------------------------------------------------------------

// handleEvents returns the recent server timeline: starting, loading mods,
// ready, crashed, restarted, backups. It answers "what is happening now" and
// "what happened recently" without the operator reading journalctl.
func (a *App) handleEvents(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	var instID int64
	if inst, err := a.requestInstance(r); err == nil {
		instID = inst.ID
	}
	events, err := a.listEvents(instID, limit)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	redactDiagnosticEvidence(events, a.hasPermission(currentUser(r).Role, authorization.PermConsoleView), a.canSeeJVMSource(r))
	writeJSON(w, 200, map[string]any{"events": events})
}

// securityActivityCondition matches the audit actions the Activity page
// groups as security events. GLOB keeps the underscores literal, unlike LIKE.
const securityActivityCondition = `(action GLOB 'login_*' OR action GLOB 'passkey_*' OR action GLOB 'invitation_*' OR action GLOB 'role_*' OR action GLOB 'account_*' OR action GLOB 'sessions_*' OR action GLOB 'user_*' OR action GLOB 'turnstile_*')`

func (a *App) handleActivity(w http.ResponseWriter, r *http.Request) {
	role := currentUser(r).Role
	canAdmin := a.hasPermission(role, authorization.PermSecurityManage)
	canConsole := a.hasPermission(role, authorization.PermConsoleUse)
	limit, offset := 200, 0
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 {
		limit = min(n, 500)
	}
	if n, err := strconv.Atoi(r.URL.Query().Get("offset")); err == nil && n > 0 {
		offset = n
	}
	var conditions []string
	var args []any
	if r.PathValue("serverID") != "" {
		conditions = append(conditions, "instance_id=?")
		args = append(args, a.requestServerID(r))
	}
	// The filter menu combines category filters and sort orders in one
	// control, so one parameter carries either kind of mode.
	order := "id DESC"
	switch r.URL.Query().Get("filter") {
	case "oldest":
		order = "id ASC"
	case "user-asc":
		order = "lower(username) ASC, id DESC"
	case "user-desc":
		order = "lower(username) DESC, id DESC"
	case "action-asc":
		order = "lower(action) ASC, id DESC"
	case "action-desc":
		order = "lower(action) DESC, id DESC"
	case "mine":
		conditions = append(conditions, "lower(username)=lower(?)")
		args = append(args, currentUser(r).Username)
	case "security":
		conditions = append(conditions, securityActivityCondition)
	case "server-management":
		conditions = append(conditions, "NOT "+securityActivityCondition)
	}
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		// Search only fields this role can actually see: detail and target
		// are redacted below for roles without the matching permission, and
		// searching them anyway would leak their contents by elimination.
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.ToLower(q))
		pattern := "%" + escaped + "%"
		fields := []string{"lower(username) LIKE ? ESCAPE '\\'", "lower(replace(action,'_',' ')) LIKE ? ESCAPE '\\'"}
		args = append(args, pattern, pattern)
		if canAdmin {
			fields = append(fields, "lower(target) LIKE ? ESCAPE '\\'")
			args = append(args, pattern)
		}
		if canAdmin && canConsole {
			fields = append(fields, "lower(detail) LIKE ? ESCAPE '\\'")
			args = append(args, pattern)
		}
		conditions = append(conditions, "("+strings.Join(fields, " OR ")+")")
	}
	where := ""
	if len(conditions) > 0 {
		where = " WHERE " + strings.Join(conditions, " AND ")
	}
	var total int64
	if err := a.DB.QueryRow(`SELECT COUNT(*) FROM audit_log`+where, args...).Scan(&total); err != nil {
		writeErr(w, 500, err)
		return
	}
	rows, err := a.DB.Query(`SELECT id, user_id, username, action, target, detail, remote_addr, occurred_at FROM audit_log`+where+
		" ORDER BY "+order+" LIMIT ? OFFSET ?", append(args, limit, offset)...)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int64
		var userID *int64
		var username, action, target, detail, remote, at string
		if rows.Scan(&id, &userID, &username, &action, &target, &detail, &remote, &at) != nil {
			continue
		}
		if action == "console_command" && !canConsole || action != "console_command" && !canAdmin {
			detail = ""
		}
		if !canAdmin {
			target = viewerAuditTarget(action, target)
		}
		item := map[string]any{
			"id": id, "username": username, "action": action,
			"target": target, "detail": detail, "at": at,
		}
		if role == authorization.RoleOwner && remote != "" {
			switch action {
			case "login_success", "login_failed", "login_passkey", "login_passkey_failed":
				item["remote_addr"] = remote
			}
		}
		out = append(out, item)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{
		"events": out, "total": total, "limit": limit, "offset": offset,
	})
}

func (a *App) websocketTopicAllowed(role authorization.Role, topic string) bool {
	switch topic {
	case "session":
		return true
	case "console":
		return a.hasPermission(role, authorization.PermConsoleView)
	case "console_use", "console_auth":
		return a.hasPermission(role, authorization.PermConsoleUse)
	case "players":
		return a.hasPermission(role, authorization.PermPlayersView)
	case "backups":
		return a.hasPermission(role, authorization.PermBackupsView)
	case "activity":
		return a.hasPermission(role, authorization.PermActivityView)
	case "schedules":
		return a.hasPermission(role, authorization.PermSchedulesManage)
	case "operations":
		return a.hasPermission(role, authorization.PermImportManage)
	case "performance", "overview_performance", "host_performance":
		return a.hasPermission(role, authorization.PermPerformanceView)
	case "servers", "overview":
		return a.hasPermission(role, authorization.PermServerView)
	default:
		return false
	}
}

// handleWS upgrades the authenticated websocket.
func (a *App) handleWS(w http.ResponseWriter, r *http.Request) {
	u, err := a.sessionUser(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, errors.New("authentication required"))
		return
	}
	id := a.activeInstanceIDQuiet()
	if r.PathValue("serverID") != "" {
		inst, err := a.requestInstance(r)
		if err != nil {
			writeErr(w, 404, err)
			return
		}
		id = inst.ID
	}
	runner := a.RunnerFor(id)
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		writeErr(w, 401, errors.New("authentication required"))
		return
	}
	token := cookie.Value
	canUse := func(topic string) bool {
		role, err := a.Auth.SessionRole(token, u.ID)
		if err != nil {
			return false
		}
		return a.websocketTopicAllowed(role, topic)
	}
	onCommand := func(raw string) {
		cmd, err := game.ConsoleCommand(raw)
		if err != nil {
			return
		}
		if err := runner.SendCommand(cmd); err == nil {
			a.auditServer(id, u.ID, u.Username, "console_command", strconv.FormatInt(id, 10), consoleAuditDetail(cmd), remoteIP(r))
		}
	}
	a.Hub.Serve(w, r, u.ID, id, auth.HashToken(token), canUse, onCommand)
}

func (a *App) handleConsoleHistory(w http.ResponseWriter, r *http.Request) {
	inst, err := a.requestInstance(r)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	p, _ := game.Lookup(inst.ServerType)
	canUse := a.hasPermission(currentUser(r).Role, authorization.PermConsoleUse)
	msg, err := console.Request(a.Home, inst.ID, "history", "", "", 5*time.Second)
	var raw []string
	if err != nil {
		// The supervisor may already have exited after a limits-scope
		// failure. Surface the persisted failure and the durable console
		// log tail instead of an empty console. The log goes through
		// the same secret/operator filtering as live history: the
		// writer redacts secrets but keeps operator-only lines, and
		// older or imported logs may contain raw secrets.
		raw = []string{}
		if ps, psErr := supervisor.LoadServerState(a.Home, inst.ID); psErr == nil &&
			ps.LimitsStatus != nil && ps.LimitsStatus.State == "failed" {
			raw = append(raw, consoleLogTail(inst.AbsoluteDir(a.Home), 100)...)
			raw = append(raw, "[bonghos] systemd-run could not create the limits scope, so the server exited without limits applied.")
		}
	} else {
		raw = msg.Lines
	}
	lines := filterConsoleHistory(raw, p, canUse)
	// Honour the requested limit (the supervisor keeps 500; the UI
	// asks for up to 1000 and trims to what it receives).
	limit := 1000
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = min(n, 1000)
		}
	}
	if len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}
	writeJSON(w, 200, lines)
}

// consoleLogTail reads the last lines of the durable console log with a
// bounded, project-confined read (no symlink escape, no whole-file load).
func consoleLogTail(root string, maxLines int) []string {
	file, err := security.OpenRegular(root, "logs/bonghos-console.log")
	if err != nil {
		return nil
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil
	}
	const maxBytes = 256 << 10
	start := info.Size() - maxBytes
	if start < 0 {
		start = 0
	}
	data := make([]byte, info.Size()-start)
	if _, err := file.ReadAt(data, start); err != nil && len(data) == 0 {
		return nil
	}
	all := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if start > 0 && len(all) > 0 {
		all = all[1:] // first line may be truncated mid-line
	}
	if len(all) > maxLines {
		all = all[len(all)-maxLines:]
	}
	lines := []string{}
	for _, line := range all {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// filterConsoleHistory redacts supervisor history into a fresh slice.
// An older supervisor may replay raw secret lines, so redaction always
// runs here and the operator filter reads the redacted slice, never
// the raw one. The input is left unmodified.
func filterConsoleHistory(raw []string, p game.Profile, canUse bool) []string {
	redacted := make([]string, 0, len(raw))
	for _, line := range raw {
		redacted = append(redacted, p.RedactConsoleLine(line))
	}
	if canUse {
		return redacted
	}
	lines := make([]string, 0, len(redacted))
	for _, line := range redacted {
		if !p.OperatorConsoleLine(line) {
			lines = append(lines, line)
		}
	}
	return lines
}
