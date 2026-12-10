package server

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/argyll-systems/argyll/engine/pkg/api"
)

var (
	ErrFeedIDMismatch = errors.New("feed ID in URL does not match feed ID in body")
	ErrListFeeds      = errors.New("failed to list feeds")
	ErrGetFeed        = errors.New("failed to get feed")
	ErrRegisterFeed   = errors.New("failed to register feed")
	ErrUpdateFeed     = errors.New("failed to update feed")
	ErrUnregisterFeed = errors.New("failed to unregister feed")
)

func (s *Server) listFeeds(c *gin.Context) {
	feeds, err := s.engine.ListFeeds()
	writeValue(c, ErrListFeeds, api.FeedsListResponse{
		Feeds: feeds,
		Count: len(feeds),
	}, err)
}

func (s *Server) createFeed(c *gin.Context) {
	f, ok := bindJSON[*api.Feed](c, MaxStepBodyBytes)
	if !ok {
		return
	}
	err := s.engine.RegisterFeed(f)
	if writeError(c, writeErrorArgs{
		sentinel: ErrRegisterFeed,
		err:      err,
	}) {
		return
	}
	c.JSON(http.StatusCreated, api.FeedRegisteredResponse{
		Feed:    f,
		Message: "Feed registered",
	})
}

func (s *Server) getFeed(c *gin.Context) {
	res, err := s.engine.GetFeed(sanitizedParam[api.FeedID](c, "feed_id"))
	writeValue(c, ErrGetFeed, res, err)
}

func (s *Server) updateFeed(c *gin.Context) {
	f, ok := bindJSON[*api.Feed](c, MaxStepBodyBytes)
	if !ok {
		return
	}
	id := sanitizedParam[api.FeedID](c, "feed_id")
	if f.ID != id {
		writeProblem(c, api.ProblemInvalid, ErrFeedIDMismatch)
		return
	}
	err := s.engine.UpdateFeed(f)
	if writeError(c, writeErrorArgs{
		sentinel: ErrUpdateFeed,
		err:      err,
	}) {
		return
	}
	c.JSON(http.StatusOK, api.FeedRegisteredResponse{
		Feed:    f,
		Message: "Feed updated",
	})
}

func (s *Server) deleteFeed(c *gin.Context) {
	err := s.engine.UnregisterFeed(sanitizedParam[api.FeedID](c, "feed_id"))
	if writeError(c, writeErrorArgs{
		sentinel: ErrUnregisterFeed,
		err:      err,
	}) {
		return
	}
	c.JSON(http.StatusOK, api.MessageResponse{
		Message: "Feed unregistered",
	})
}
