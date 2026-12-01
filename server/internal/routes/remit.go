package routes

import (
	"encoding/json"
	"log"
	"net/url"
	"os"
	"strings"

	"github.com/gofiber/fiber/v3"

	"mayelai/server/internal/auth"
)

// Send money home, phase 0: the transfer services people can compare and
// open. Mayel'AI never moves the money. Referral links come from the
// REMIT_LINKS setting ({"remitly":"https://…", …}) once a program approves
// us; until then each service's own site is used.

type remitProvider struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Referral bool   `json:"referral"` // Mayel'AI may earn a fee when someone sends through this link
}

var remitProviders = []remitProvider{
	{ID: "remitly", Name: "Remitly", URL: "https://www.remitly.com"},
	{ID: "wise", Name: "Wise", URL: "https://wise.com"},
	{ID: "sendwave", Name: "Sendwave", URL: "https://www.sendwave.com"},
	{ID: "worldremit", Name: "WorldRemit", URL: "https://www.worldremit.com"},
	{ID: "taptapsend", Name: "Taptap Send", URL: "https://www.taptapsend.com"},
	{ID: "lemfi", Name: "LemFi", URL: "https://lemfi.com"},
	{ID: "westernunion", Name: "Western Union", URL: "https://www.westernunion.com"},
	{ID: "moneygram", Name: "MoneyGram", URL: "https://www.moneygram.com"},
}

// remitList applies referral links from the setting: https only, known services only.
func remitList(setting string) []remitProvider {
	out := make([]remitProvider, len(remitProviders))
	copy(out, remitProviders)
	if strings.TrimSpace(setting) == "" {
		return out
	}
	links := map[string]string{}
	if err := json.Unmarshal([]byte(setting), &links); err != nil {
		log.Printf("REMIT_LINKS: %v", err)
		return out
	}
	for i := range out {
		if u, ok := links[out[i].ID]; ok {
			if p, err := url.Parse(u); err == nil && p.Scheme == "https" && p.Host != "" {
				out[i].URL, out[i].Referral = u, true
			}
		}
	}
	return out
}

func validProvider(id string) bool {
	for _, p := range remitProviders {
		if p.ID == id {
			return true
		}
	}
	return false
}

//	GET  /api/remit/providers          the services to compare and open
//	POST /api/remit/click              {provider, country}: someone opened one
func registerRemit(api fiber.Router, d Deps) {
	list := remitList(os.Getenv("REMIT_LINKS"))
	api.Get("/remit/providers", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"providers": list})
	})
	api.Post("/remit/click", func(c fiber.Ctx) error {
		var body struct {
			Provider string `json:"provider"`
			Country  string `json:"country"`
		}
		if err := c.Bind().JSON(&body); err != nil || !validProvider(body.Provider) || len(body.Country) > 3 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Unknown service."})
		}
		if _, err := d.Store.Pool().Exec(c.Context(), `INSERT INTO remit_clicks (user_id, provider, country) VALUES ($1, $2, $3)`,
			auth.UserID(c), body.Provider, strings.ToUpper(body.Country)); err != nil {
			log.Printf("remit click: %v", err)
		}
		return c.JSON(fiber.Map{"ok": true})
	})
}
