import { useCallback, useEffect } from "react";
import { Schema, Feed, Step } from "@/app/api";
import { CatalogSpaces, useFlowStore } from "@/app/store/flowStore";
import { WebSocketEvent, WebSocketSubscribed } from "@/app/types/websocket";
import type { useWebSocketClient } from "@/app/hooks/useWebSocketClient";

type CatalogPayload = {
  steps?: Record<string, Step>;
  spaces?: CatalogSpaces;
  feeds?: Record<string, Feed>;
  schemas?: Record<string, Schema>;
};

type SocketClient = ReturnType<typeof useWebSocketClient>;

const CATALOG_EVENT_TYPES = [
  "step_registered",
  "step_unregistered",
  "step_updated",
  "space_registered",
  "space_unregistered",
  "space_updated",
  "feed_registered",
  "feed_unregistered",
  "feed_updated",
  "schema_registered",
  "schema_unregistered",
  "schema_updated",
];

export function useCatalogSubscription(socketClient: SocketClient) {
  const addStep = useFlowStore((state) => state.addStep);
  const updateStep = useFlowStore((state) => state.updateStep);
  const removeStep = useFlowStore((state) => state.removeStep);
  const setStepSpaces = useFlowStore((state) => state.setStepSpaces);
  const setSpace = useFlowStore((state) => state.setSpace);
  const removeSpace = useFlowStore((state) => state.removeSpace);
  const setFeed = useFlowStore((state) => state.setFeed);
  const removeFeed = useFlowStore((state) => state.removeFeed);
  const setSchema = useFlowStore((state) => state.setSchema);
  const removeSchema = useFlowStore((state) => state.removeSchema);

  const handleCatalogEvent = useCallback(
    (event: WebSocketEvent | WebSocketSubscribed) => {
      if (event.type === "subscribed") {
        const { setCatalogState } = useFlowStore.getState();
        const payload = (event as WebSocketSubscribed).items[0]?.data as
          CatalogPayload | undefined;
        setCatalogState(
          payload?.steps ?? {},
          payload?.spaces ?? {},
          payload?.feeds ?? {},
          payload?.schemas ?? {}
        );
        return;
      }

      const wsEvent = event as WebSocketEvent;
      switch (wsEvent.type) {
        case "step_registered": {
          const step = wsEvent.data?.step;
          if (step) {
            addStep(step);
            setStepSpaces(step.id, wsEvent.data?.spaces ?? []);
          }
          break;
        }
        case "step_unregistered": {
          const stepId = wsEvent.data?.step_id;
          if (stepId) {
            removeStep(stepId);
            setStepSpaces(stepId, []);
          }
          break;
        }
        case "step_updated": {
          const step = wsEvent.data?.step;
          if (step) {
            updateStep(step);
            setStepSpaces(step.id, wsEvent.data?.spaces ?? []);
          }
          break;
        }
        case "space_registered":
        case "space_updated": {
          const space = wsEvent.data?.space;
          if (space) {
            setSpace(space, wsEvent.data?.step_ids ?? []);
          }
          break;
        }
        case "space_unregistered": {
          const spaceId = wsEvent.data?.space_id;
          if (spaceId) removeSpace(spaceId);
          break;
        }
        case "feed_registered":
        case "feed_updated": {
          const feed = wsEvent.data?.feed;
          if (feed) setFeed(feed);
          break;
        }
        case "feed_unregistered": {
          const feedId = wsEvent.data?.feed_id;
          if (feedId) removeFeed(feedId);
          break;
        }
        case "schema_registered":
        case "schema_updated": {
          const schema = wsEvent.data?.schema;
          if (schema) setSchema(schema);
          break;
        }
        case "schema_unregistered": {
          const name = wsEvent.data?.name;
          if (name) removeSchema(name);
          break;
        }
        default:
          break;
      }
    },
    [
      addStep,
      removeStep,
      updateStep,
      setStepSpaces,
      setFeed,
      removeFeed,
      setSchema,
      removeSchema,
    ]
  );

  useEffect(() => {
    const subscriptionId = socketClient.subscribe(
      {
        aggregate_ids: [["catalog"]],
        include_state: true,
        event_types: CATALOG_EVENT_TYPES,
      },
      handleCatalogEvent
    );
    return () => {
      socketClient.unsubscribe(subscriptionId);
    };
  }, [handleCatalogEvent, socketClient.subscribe, socketClient.unsubscribe]);
}
