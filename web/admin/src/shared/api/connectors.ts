import { request } from "./client";
import type {
  SnapshotPreview,
  ConnectorClient,
  ConnectorCredentials,
  ConnectorRun,
  ConnectorStatus,
  IntegrationMode,
  ManagedParserCatalogItem,
  SourceQualityPolicy,
} from "../model";

export const connectors = {
  connectors: async () =>
    (await request<{ items: ConnectorClient[] }>("/api/connectors")).items,
  connectorCatalog: async () =>
    (
      await request<{ items: ManagedParserCatalogItem[] }>(
        "/api/connectors/catalog",
      )
    ).items,
  createConnector: (payload: {
    integration_mode: IntegrationMode;
    parser_id: string;
    declarative_url: string;
    update_interval: number;
    university_id: string;
    university_name: string;
    university_full_name: string;
    schedule_url: string;
    timezone: string;
    locale: string;
    display_name: string;
    description: string;
    maintainer_name: string;
    maintainer_url: string;
  }) =>
    request<{
      connector: ConnectorClient;
      credentials?: ConnectorCredentials;
      credentials_warning: string;
    }>("/api/connectors", { method: "POST", body: JSON.stringify(payload) }),
  connectorActivation: (id: string) =>
    request<SnapshotPreview>(
      `/api/connectors/${encodeURIComponent(id)}/activation`,
    ),
  updateConnector: (
    id: string,
    payload: {
      status?: ConnectorStatus;
      quality_policy?: SourceQualityPolicy;
      snapshot_id?: string;
      expected_current_snapshot_id?: string;
    },
  ) =>
    request<{ connector: ConnectorClient }>(
      `/api/connectors/${encodeURIComponent(id)}`,
      { method: "PATCH", body: JSON.stringify(payload) },
    ),
  rotateConnectorKey: (id: string) =>
    request<{
      credentials: ConnectorCredentials;
      credentials_warning: string;
    }>(`/api/connectors/${encodeURIComponent(id)}/rotate-key`, {
      method: "POST",
    }),
  connectorRuns: async (id: string) =>
    (
      await request<{ items: ConnectorRun[] }>(
        `/api/connectors/${encodeURIComponent(id)}/runs`,
      )
    ).items,
};
