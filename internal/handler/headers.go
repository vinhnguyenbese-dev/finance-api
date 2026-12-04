package handler

import "github.com/gin-gonic/gin"

// FrameGuard tells browsers never to show a response inside a frame, so no
// other page can lay the web pages under its own buttons and trick a click on
// a delete button (clickjacking). frame-ancestors is the current header;
// X-Frame-Options covers browsers that predate it. The headers are set before
// the handlers run, so redirects and rejected requests carry them too.
func FrameGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Content-Security-Policy", "frame-ancestors 'none'")
		c.Header("X-Frame-Options", "DENY")
		c.Next()
	}
}
