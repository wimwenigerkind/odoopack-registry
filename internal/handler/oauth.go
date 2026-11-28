package handler

import "github.com/gin-gonic/gin"

// OAuthToken serves POST /oauth/token for the grants the registry offers and
// refuses every other.
func OAuthToken(devices *DeviceHandler, workloads *WorkloadIdentityHandler) gin.HandlerFunc {
	return func(c *gin.Context) {
		oauthForm(c)
		switch c.PostForm("grant_type") {
		case deviceGrantType:
			devices.token(c)
		case tokenExchangeGrantType:
			workloads.exchange(c)
		case "":
			oauthError(c, "invalid_request", "grant_type is missing")
		default:
			oauthError(c, "unsupported_grant_type", "only the device code and token exchange grants are supported")
		}
	}
}
