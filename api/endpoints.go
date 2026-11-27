package api

import (
	"net/http"

	"personae-fasti/internal/handler"
	"personae-fasti/internal/service"
)

// TODO: Sort and move endpoints to appropriate handlers.
func (api *APIServer) SetHandlers(
	gameService *service.GameService,
	authHandler *handler.AuthHandler,
	gameHandler *handler.GameHandler,
	playerHandler *handler.PlayerHandler,
	recordHandler *handler.RecordHandler,
	entitiesHandler *handler.EntitiesHandler,
	questHandler *handler.QuestHandler,
	appHandler *handler.AppHandler,
	imageHandler *handler.ImageHandler,
) {
	explicitGame := gameScope{games: gameService}

	/* LOGIN */
	api.router.HandleFunc("GET /login", AuthAdapt(api.auth, authHandler.LoginByToken))
	api.router.HandleFunc("POST /logout", api.cookieOrigin(Adapt(authHandler.Logout)))
	api.router.HandleFunc("POST /refresh", api.cookieOrigin(Adapt(authHandler.Refresh)))
	api.router.HandleFunc("GET /login/{username}", Adapt(authHandler.LoginByUsername))
	api.router.HandleFunc("POST /login", api.cookieOrigin(Adapt(authHandler.Login)))
	api.router.HandleFunc("POST /signup", api.cookieOrigin(Adapt(authHandler.SignUp)))

	/* GAME */
	api.router.HandleFunc("POST /game", AuthAdapt(api.auth, gameHandler.CreateNewGame))

	/* PLAYER */
	api.router.HandleFunc("POST /player/invite/accept/{inviteCode}", AuthAdapt(api.auth, playerHandler.AcceptGameInvite))
	api.router.HandleFunc("POST /player/invite/refuse/{inviteCode}", AuthAdapt(api.auth, playerHandler.RefuseGameInvite))
	api.router.HandleFunc("GET /player/settings", AuthAdapt(api.auth, playerHandler.GetPlayerSettings))
	api.router.HandleFunc("GET /notes", AuthAdapt(api.auth, playerHandler.GetPersonalNote))
	api.router.HandleFunc("PUT /notes", AuthAdapt(api.auth, playerHandler.UpdatePersonalNote))

	/* GAME-SCOPED ROUTES */
	gameRouter := http.NewServeMux()
	gameRouter.HandleFunc("GET /game/{gameExt}", gameAdapt(api.auth, gameScope{games: gameService, details: true}, gameHandler.GetPlayerGameByExt))
	gameRouter.HandleFunc("GET /game/{gameExt}/records", gameAdapt(api.auth, explicitGame, recordHandler.GetPlayerCurrentGameRecords))
	gameRouter.HandleFunc("POST /game/{gameExt}/record", gameAdapt(api.auth, explicitGame, recordHandler.PostPlayerCurrentGameRecord))
	gameRouter.HandleFunc("PUT /game/{gameExt}/record/{ext}", gameAdapt(api.auth, explicitGame, recordHandler.EditPlayerCurrentGameRecord))
	gameRouter.HandleFunc("DELETE /game/{gameExt}/record/{ext}", gameAdapt(api.auth, explicitGame, recordHandler.DeletePlayerCurrentGameRecord))
	gameRouter.HandleFunc("GET /game/{gameExt}/chars", gameAdapt(api.auth, explicitGame, entitiesHandler.GetPlayerCurrentGameChars))
	gameRouter.HandleFunc("GET /game/{gameExt}/char/{ext}", gameAdapt(api.auth, explicitGame, entitiesHandler.GetPlayerCurrentGameCharByExt))
	gameRouter.HandleFunc("POST /game/{gameExt}/char", gameAdapt(api.auth, explicitGame, entitiesHandler.PostPlayerCurrentGameChar))
	gameRouter.HandleFunc("PUT /game/{gameExt}/char/{ext}", gameAdapt(api.auth, explicitGame, entitiesHandler.EditPlayerCurrentGameChar))
	gameRouter.HandleFunc("GET /game/{gameExt}/npcs", gameAdapt(api.auth, explicitGame, entitiesHandler.GetPlayerCurrentGameNPCs))
	gameRouter.HandleFunc("GET /game/{gameExt}/npc/{ext}", gameAdapt(api.auth, explicitGame, entitiesHandler.GetPlayerCurrentGameNPCByExt))
	gameRouter.HandleFunc("POST /game/{gameExt}/npc", gameAdapt(api.auth, explicitGame, entitiesHandler.PostPlayerCurrentGameNPC))
	gameRouter.HandleFunc("PUT /game/{gameExt}/npc/{ext}", gameAdapt(api.auth, explicitGame, entitiesHandler.EditPlayerCurrentGameNPC))
	gameRouter.HandleFunc("GET /game/{gameExt}/locations", gameAdapt(api.auth, explicitGame, entitiesHandler.GetPlayerCurrentGameLocations))
	gameRouter.HandleFunc("GET /game/{gameExt}/location/{ext}", gameAdapt(api.auth, explicitGame, entitiesHandler.GetPlayerCurrentGameLocationByExt))
	gameRouter.HandleFunc("POST /game/{gameExt}/location", gameAdapt(api.auth, explicitGame, entitiesHandler.PostPlayerCurrentGameLocation))
	gameRouter.HandleFunc("PUT /game/{gameExt}/location/{ext}", gameAdapt(api.auth, explicitGame, entitiesHandler.EditPlayerCurrentGameLocation))
	gameRouter.HandleFunc("GET /game/{gameExt}/suggestions", gameAdapt(api.auth, explicitGame, entitiesHandler.GetPlayerCurrentGameSuggestions))
	gameRouter.HandleFunc("GET /game/{gameExt}/quests", gameAdapt(api.auth, explicitGame, questHandler.GetPlayerCurrentGameQuests))
	gameRouter.HandleFunc("GET /game/{gameExt}/quest/{ext}", gameAdapt(api.auth, explicitGame, questHandler.GetPlayerCurrentGameQuestByExt))
	gameRouter.HandleFunc("POST /game/{gameExt}/quest", gameAdapt(api.auth, explicitGame, questHandler.PostPlayerCurrentGameQuest))
	gameRouter.HandleFunc("PUT /game/{gameExt}/quest/{ext}", gameAdapt(api.auth, explicitGame, questHandler.EditPlayerCurrentGameQuest))
	gameRouter.HandleFunc("PATCH /game/{gameExt}/quest/{ext}/complete", gameAdapt(api.auth, explicitGame, questHandler.CompletePlayerCurrentGameQuest))
	gameRouter.HandleFunc("PATCH /game/{gameExt}/quest/{ext}/fail", gameAdapt(api.auth, explicitGame, questHandler.FailPlayerCurrentGameQuest))
	gameRouter.HandleFunc("PATCH /game/{gameExt}/quest/{ext}/reset", gameAdapt(api.auth, explicitGame, questHandler.ResetPlayerCurrentGameQuest))
	gameRouter.HandleFunc("PATCH /game/{gameExt}/quest/{ext}/tasks", gameAdapt(api.auth, explicitGame, questHandler.UpdatePlayerCurrentGameQuestTasks))
	gameRouter.HandleFunc("PUT /game/{gameExt}", gameAdapt(api.auth, explicitGame, gameHandler.EditGame))
	gameRouter.HandleFunc("POST /game/{gameExt}/session", gameAdapt(api.auth, explicitGame, gameHandler.StartNewGameSession))
	gameRouter.HandleFunc("PATCH /game/{gameExt}/session/{number}", gameAdapt(api.auth, explicitGame, gameHandler.EditGameSession))
	gameRouter.HandleFunc("DELETE /game/{gameExt}/session/last", gameAdapt(api.auth, explicitGame, gameHandler.RemoveLastGameSession))
	gameRouter.HandleFunc("POST /game/{gameExt}/invite/{username}", gameAdapt(api.auth, explicitGame, gameHandler.InvitePlayer))
	gameRouter.HandleFunc("DELETE /game/{gameExt}/invite/{username}", gameAdapt(api.auth, explicitGame, gameHandler.RemovePlayerInvite))
	gameRouter.HandleFunc("PUT /game/{gameExt}/settings", gameAdapt(api.auth, explicitGame, gameHandler.PutGameSettings))
	gameRouter.HandleFunc("GET /game/{gameExt}/entity/{type}/{ext}/images", gameAdapt(api.auth, explicitGame, imageHandler.List))
	gameRouter.HandleFunc("POST /game/{gameExt}/entity/{type}/{ext}/image/external", gameAdapt(api.auth, explicitGame, imageHandler.CreateExternal))
	gameRouter.HandleFunc("POST /game/{gameExt}/entity/{type}/{ext}/image", ImageAdapt(api.auth, explicitGame, 32<<20, api.imageUploadTimeout, imageHandler.Upload))
	gameRouter.HandleFunc("DELETE /game/{gameExt}/image/{imageExt}", gameAdapt(api.auth, explicitGame, imageHandler.Delete))
	gameRouter.HandleFunc("PATCH /game/{gameExt}/image/{imageExt}/main", gameAdapt(api.auth, explicitGame, imageHandler.SetMain))
	gameRouter.HandleFunc("GET /game/{gameExt}/storage/quota", gameAdapt(api.auth, explicitGame, imageHandler.GetQuota))
	api.router.Handle("/game/", gameRouter)

	api.router.HandleFunc("GET /player/resource-game", AuthAdapt(api.auth, gameHandler.FindResourceGame))

	/* APPLICATION */
	api.router.HandleFunc("POST /feedback", AuthAdapt(api.auth, appHandler.PostFeedback))
}
