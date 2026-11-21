package routes

import (
	"errors"

	"github.com/gofiber/fiber/v3"

	"mayelai/server/internal/world"
)

// registerWorld: public country data for "Invest back home".
//
//	GET /api/world/countries          supported countries
//	GET /api/world/countries/:code    indicators and dollar rate (ISO3 code)
func registerWorld(api fiber.Router, d Deps) {
	if d.World == nil {
		return
	}
	w := api.Group("/world")
	w.Get("/countries", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"countries": d.World.List()})
	})
	w.Get("/countries/:code", func(c fiber.Ctx) error {
		v, err := d.World.Country(c.Context(), c.Params("code"))
		if errors.Is(err, world.ErrUnknown) {
			return jsonError(c, fiber.StatusNotFound, "We don't have data for this country yet.")
		}
		if err != nil {
			return jsonError(c, fiber.StatusBadGateway, "Couldn't load country data. Please try again.")
		}
		c.Set("Cache-Control", "private, max-age=3600")
		return c.JSON(v)
	})
}
