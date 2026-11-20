package routes

import (
	"errors"
	"log"

	"github.com/gofiber/fiber/v3"

	"mayelai/server/internal/auth"
	"mayelai/server/internal/sms"
)

// Text alerts: the person's phone number, confirmed with a texted code.
//
//	GET    /api/sms           {available, phone, pending}
//	POST   /api/sms/start     {phone, lang} -> {pending}   texts a code
//	POST   /api/sms/verify    {code}        -> {phone}
//	DELETE /api/sms                                        forgets the number
func registerSMS(api fiber.Router, d Deps) {
	g := api.Group("/sms")
	g.Get("/", func(c fiber.Ctx) error {
		if !d.SMS.Enabled() {
			return c.JSON(fiber.Map{"available": false})
		}
		p, err := d.SMS.Phone(c.Context(), auth.UserID(c))
		if err != nil {
			return internal(c, err)
		}
		return c.JSON(fiber.Map{"available": true, "phone": p.Phone, "pending": p.Pending})
	})
	on := func(c fiber.Ctx) error {
		if !d.SMS.Enabled() {
			return jsonError(c, fiber.StatusServiceUnavailable, "Text alerts aren't available yet.")
		}
		return c.Next()
	}
	g.Post("/start", on, func(c fiber.Ctx) error {
		var body struct {
			Phone string `json:"phone"`
			Lang  string `json:"lang"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return smsError(c, sms.ErrInvalid)
		}
		phone, err := d.SMS.Start(c.Context(), auth.UserID(c), body.Phone, body.Lang)
		if err != nil {
			return smsError(c, err)
		}
		return c.JSON(fiber.Map{"pending": phone})
	})
	g.Post("/verify", on, func(c fiber.Ctx) error {
		var body struct {
			Code string `json:"code"`
		}
		if err := decodeStrict(c, &body); err != nil {
			return smsError(c, sms.ErrBadCode)
		}
		phone, err := d.SMS.Verify(c.Context(), auth.UserID(c), body.Code)
		if err != nil {
			return smsError(c, err)
		}
		return c.JSON(fiber.Map{"phone": phone})
	})
	g.Delete("/", on, func(c fiber.Ctx) error {
		if err := d.SMS.Remove(c.Context(), auth.UserID(c)); err != nil {
			return internal(c, err)
		}
		return c.JSON(fiber.Map{"ok": true})
	})
}

func smsError(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, sms.ErrInvalid):
		return jsonError(c, fiber.StatusBadRequest, "Enter a mobile number with its country code, like +1 555 123 4567.")
	case errors.Is(err, sms.ErrBadNumber):
		return jsonError(c, fiber.StatusBadRequest, "We can't text this number. Please use a mobile number.")
	case errors.Is(err, sms.ErrOptedOut):
		return jsonError(c, fiber.StatusBadRequest, "This number replied STOP. Text START to it from your phone's reply, then try again.")
	case errors.Is(err, sms.ErrWait):
		return jsonError(c, fiber.StatusTooManyRequests, "Please wait a minute before asking for a new code.")
	case errors.Is(err, sms.ErrTooMany):
		return jsonError(c, fiber.StatusTooManyRequests, "Too many codes today. Please try again tomorrow.")
	case errors.Is(err, sms.ErrBadCode):
		return jsonError(c, fiber.StatusBadRequest, "That code isn't right. Check the text and try again.")
	case errors.Is(err, sms.ErrNoCode):
		return jsonError(c, fiber.StatusBadRequest, "This code has expired. Ask for a new one.")
	case errors.Is(err, sms.ErrDisabled):
		return jsonError(c, fiber.StatusServiceUnavailable, "Text alerts aren't available yet.")
	}
	var te *sms.TwilioError
	if errors.As(err, &te) {
		log.Printf("[SMS] %v", te)
		return jsonError(c, fiber.StatusBadGateway, "We couldn't send the text. Please try again in a moment.")
	}
	return internal(c, err)
}
