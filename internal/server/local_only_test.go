package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ananthakumaran/paisa/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func localOnlyRouter(store *config.Store) *gin.Engine {
	router := gin.New()
	router.Use(UnconfiguredLocalOnlyMiddleware(Deps{Config: store}))
	router.GET("/api/dashboard", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"success": true})
	})
	return router
}

func TestUnconfiguredLocalOnlyAllowsExistingInstallation(t *testing.T) {
	store := config.NewStore()
	require.NoError(t, store.Load([]byte("journal_path: main.ledger\ndb_path: paisa.db\n"), ""))
	enforceUnconfiguredLocalOnly.Store(true)
	t.Cleanup(func() { enforceUnconfiguredLocalOnly.Store(false) })

	request := httptest.NewRequest(http.MethodGet, "/api/dashboard", nil)
	request.RemoteAddr = "203.0.113.9:1234"
	response := httptest.NewRecorder()
	localOnlyRouter(store).ServeHTTP(response, request)

	assert.Equal(t, http.StatusOK, response.Code)
}

func TestUnconfiguredLocalOnlyBlocksFreshRemoteInstallation(t *testing.T) {
	store := config.NewStore()
	store.MarkAutoCreated()
	enforceUnconfiguredLocalOnly.Store(true)
	t.Cleanup(func() { enforceUnconfiguredLocalOnly.Store(false) })

	request := httptest.NewRequest(http.MethodGet, "/api/dashboard", nil)
	request.RemoteAddr = "203.0.113.9:1234"
	response := httptest.NewRecorder()
	localOnlyRouter(store).ServeHTTP(response, request)

	assert.Equal(t, http.StatusForbidden, response.Code)
}
