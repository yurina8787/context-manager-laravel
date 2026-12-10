package routes

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/probe"
	"app/models"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", version)

	// Spike-only helpers so the browser tests can inspect and reset server state.
	route.Get("/spike/state", spikeState)
	route.Post("/spike/reset", spikeReset)
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}

func spikeState(r *web.Request) *web.Response {
	mode, err := models.RegistrationMode(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"registration_mode": mode, "probe_hits": probe.Hits()})
}

func spikeReset(r *web.Request) *web.Response {
	probe.Reset()
	if err := models.SetRegistrationMode(r, models.RegistrationInviteOnly); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]string{"status": "ok"})
}
