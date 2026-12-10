package events

import (
	"github.com/argyll-systems/timebox"

	"github.com/argyll-systems/argyll/engine/pkg/api"
)

const CatalogPrefix = "catalog"

var (
	CatalogKey = timebox.NewAggregateType(CatalogPrefix)

	CatalogAppliers = makeCatalogAppliers()
)

// NewCatalogState creates an empty catalog state with initialized maps
func NewCatalogState() api.CatalogState {
	return api.CatalogState{
		Steps: api.Steps{},
		Spaces: api.Spaces{
			Defined:  api.Map[api.SpaceID, api.Space]{},
			Selected: api.Map[api.SpaceID, api.Slice[api.StepID]]{},
		},
		Feeds:      api.Feeds{},
		Attributes: api.AttributeGraph{},
		Schemas:    api.Schemas{},
	}
}

// IsCatalogEvent returns true if the event is for the catalog aggregate
func IsCatalogEvent(ev *timebox.Event) bool {
	return IsCatalogEventID(ev.AggregateID)
}

// IsCatalogEventID returns true if the ID is for the catalog aggregate
func IsCatalogEventID(id timebox.AggregateID) bool {
	return id == CatalogKey
}

func makeCatalogAppliers() timebox.Appliers[api.CatalogState] {
	return MakeAppliers(map[api.EventType]timebox.Applier[api.CatalogState]{
		api.EventTypeStepRegistered:     timebox.MakeApplier(stepRegistered),
		api.EventTypeStepUnregistered:   timebox.MakeApplier(stepUnregistered),
		api.EventTypeStepUpdated:        timebox.MakeApplier(stepUpdated),
		api.EventTypeSpaceRegistered:    timebox.MakeApplier(spaceRegistered),
		api.EventTypeSpaceUpdated:       timebox.MakeApplier(spaceUpdated),
		api.EventTypeSpaceUnregistered:  timebox.MakeApplier(spaceUnregistered),
		api.EventTypeFeedRegistered:     timebox.MakeApplier(feedRegistered),
		api.EventTypeFeedUpdated:        timebox.MakeApplier(feedUpdated),
		api.EventTypeFeedUnregistered:   timebox.MakeApplier(feedUnregistered),
		api.EventTypeSchemaRegistered:   timebox.MakeApplier(schemaRegistered),
		api.EventTypeSchemaUpdated:      timebox.MakeApplier(schemaUpdated),
		api.EventTypeSchemaUnregistered: timebox.MakeApplier(schemaUnregistered),
	})
}

func feedRegistered(
	cat api.CatalogState, ev *timebox.Event, data api.FeedRegisteredEvent,
) api.CatalogState {
	return cat.SetFeed(data.Feed.ID, data.Feed).SetLastUpdated(ev.Timestamp)
}

func feedUpdated(
	cat api.CatalogState, ev *timebox.Event, data api.FeedUpdatedEvent,
) api.CatalogState {
	return cat.SetFeed(data.Feed.ID, data.Feed).SetLastUpdated(ev.Timestamp)
}

func feedUnregistered(
	cat api.CatalogState, ev *timebox.Event, data api.FeedUnregisteredEvent,
) api.CatalogState {
	return cat.DeleteFeed(data.FeedID).SetLastUpdated(ev.Timestamp)
}

func schemaRegistered(
	cat api.CatalogState, ev *timebox.Event, data api.SchemaRegisteredEvent,
) api.CatalogState {
	return cat.SetSchema(data.Schema).SetLastUpdated(ev.Timestamp)
}

func schemaUpdated(
	cat api.CatalogState, ev *timebox.Event, data api.SchemaUpdatedEvent,
) api.CatalogState {
	return cat.SetSchema(data.Schema).SetLastUpdated(ev.Timestamp)
}

func schemaUnregistered(
	cat api.CatalogState, ev *timebox.Event, data api.SchemaUnregisteredEvent,
) api.CatalogState {
	return cat.DeleteSchema(data.Name).SetLastUpdated(ev.Timestamp)
}

func stepRegistered(
	cat api.CatalogState, ev *timebox.Event, data api.StepRegisteredEvent,
) api.CatalogState {
	return cat.
		SetStep(data.Step.ID, data.Step).
		SetStepSpaces(data.Step.ID, data.Spaces).
		SetLastUpdated(ev.Timestamp)
}

func stepUnregistered(
	cat api.CatalogState, ev *timebox.Event, data api.StepUnregisteredEvent,
) api.CatalogState {
	return cat.
		DeleteStep(data.StepID).
		SetStepSpaces(data.StepID, nil).
		SetLastUpdated(ev.Timestamp)
}

func stepUpdated(
	cat api.CatalogState, ev *timebox.Event, data api.StepUpdatedEvent,
) api.CatalogState {
	return cat.
		SetStep(data.Step.ID, data.Step).
		SetStepSpaces(data.Step.ID, data.Spaces).
		SetLastUpdated(ev.Timestamp)
}

func spaceRegistered(
	cat api.CatalogState, ev *timebox.Event, data api.SpaceRegisteredEvent,
) api.CatalogState {
	return cat.
		SetSpace(data.Space.ID, data.Space).
		SetSpaceSelection(data.Space.ID, data.StepIDs).
		SetLastUpdated(ev.Timestamp)
}

func spaceUpdated(
	cat api.CatalogState, ev *timebox.Event, data api.SpaceUpdatedEvent,
) api.CatalogState {
	return cat.
		SetSpace(data.Space.ID, data.Space).
		SetSpaceSelection(data.Space.ID, data.StepIDs).
		SetLastUpdated(ev.Timestamp)
}

func spaceUnregistered(
	cat api.CatalogState, ev *timebox.Event, data api.SpaceUnregisteredEvent,
) api.CatalogState {
	return cat.
		DeleteSpace(data.SpaceID).
		DeleteSpaceSelection(data.SpaceID).
		SetLastUpdated(ev.Timestamp)
}
