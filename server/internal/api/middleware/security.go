package middleware

import (
	"strings"

	"github.com/gofiber/fiber/v2"
)

// SecureHeaders adds conservative security headers to every response.
func SecureHeaders() fiber.Handler {
	return func(c *fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("X-Frame-Options", "DENY")
		c.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		// HLS playlists/segments opened directly in a browser tab are rendered
		// by the browser's built-in media player, which inherits this CSP —
		// "default-src 'none'" would block the media from loading itself.
		if !strings.HasPrefix(c.Path(), "/hls/") {
			c.Set("Content-Security-Policy", "default-src 'none'")
		}
		c.Set("Referrer-Policy", "no-referrer")
		return c.Next()
	}
}
